// Package service is the `service` check verb: it observes whether a service runs where the check runs, whether
// it starts by itself, and whether any service failed (D-VERB-6).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for
// the copy its binary carries, and cmd/serve starts the same server as a process of its own
// (D-CORE-4, D-PROTO-3).
package service

import (
	"context"
	"embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/opencharly/plugin-service/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

//go:embed cue.mod schema
var module embed.FS

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	return sdk.NewVerbServer("github.com/opencharly/plugin-service", module, "schema", "service", observe)
}

// The probe prints the init system and then its answers, each after a line `--`. systemd says itself whether it
// runs the place; where it does not, supervisord does, and that has one manager for every scope. The exit status of
// supervisorctl status tells the states of the programs, up to 3, so the answer is read; 4 is no answer at all.
//
// systemctl finds the manager of a user through XDG_RUNTIME_DIR, which only a login sets.
const (
	probe = `case "$(command -v systemctl >/dev/null && systemctl is-system-running)" in
""|offline) echo supervisord; echo --; supervisorctl status "$name"; echo --; supervisorctl avail || exit; echo --; supervisorctl status; [ $? -lt 4 ];;
*) echo systemd; echo --
if [ "$scope" = user ]; then export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"; fi
systemctl "--$scope" show -p Names,LoadState,ActiveState,UnitFileState -- "$name.service"; echo --
systemctl "--$scope" list-units --failed --type=service --full --plain --no-legend --no-pager;;
esac`
	separator = "--\n"
)

// input is #ServiceCheck. The generated ServiceCheck omits `ignore`, which the schema declares only when
// `none_failed` is true (S7), so the one field is named here beside the generated type; the schema still
// refuses `ignore` without `none_failed: true`.
type input struct {
	params.ServiceCheck
	Ignore spec.TextSet `json:"ignore"`
}

func observe(ctx context.Context, check *sdk.VerbCheck, in input) (spec.CheckOutput, error) {
	stdout, stderr, exit, err := check.Run(ctx, fmt.Sprintf("name=%s; scope=%s; %s", shellquote.ShellQuote(string(in.Name)), shellquote.ShellQuote(string(in.Scope)), probe))
	if err != nil {
		return spec.CheckOutput{}, err
	}
	if exit != 0 {
		return spec.CheckOutput{}, callerror.Errorf("unavailable", "%s: %s", in.Name, strings.TrimSpace(stdout+stderr))
	}
	is, err := read(string(in.Name), stdout)
	if err != nil {
		return spec.CheckOutput{}, callerror.Errorf("unavailable", "%s: %s %s", in.Name, err, strings.TrimSpace(stderr))
	}

	seen := fmt.Sprintf("the service %s is %s", in.Name, is.state)
	want := down
	if in.Present {
		want = running
	}
	if is.is != want {
		return kit.Failf("%s", seen), nil
	}
	if in.Enabled != nil && *in.Enabled != is.enabled {
		return kit.Failf("%s: enabled: it starts by itself: %t", seen, is.enabled), nil
	}
	if in.None_failed {
		failed := slices.DeleteFunc(is.failed, func(name string) bool { return slices.Contains(in.Ignore, spec.Text(name)) })
		if len(failed) > 0 {
			return kit.Failf("%s: none_failed: %s failed", seen, strings.Join(failed, ", ")), nil
		}
	}
	return kit.Observe(seen), nil
}

// What a service does. One that is on its way from one to the other is neither, and a check of it is repeated by
// its `retry`.
const (
	changing = iota
	running
	down
)

type seen struct {
	is      int
	state   string // the init system's word for it
	enabled bool
	failed  []string
}

func read(name, output string) (seen, error) {
	parts := strings.Split(output, separator)
	switch {
	case len(parts) == 3 && parts[0] == "systemd\n":
		return systemd(name, parts[1], parts[2])
	case len(parts) == 4 && parts[0] == "supervisord\n":
		return supervisord(name, parts[1], parts[2], parts[3])
	}
	return seen{}, fmt.Errorf("the init system answers %q", output)
}

// systemd reads what `systemctl show` and `systemctl list-units` print.
func systemd(name, unit, failed string) (seen, error) {
	property := map[string]string{}
	for line := range strings.Lines(unit) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		property[key] = value
	}
	is := seen{state: property["ActiveState"]}
	switch is.state {
	case "active", "reloading", "refreshing":
		is.is = running
	case "inactive", "failed":
		is.is = down
	case "":
		return is, fmt.Errorf("systemd answers %q", unit)
	}
	if property["LoadState"] == "not-found" {
		is.state = "not known to systemd"
	}
	// systemctl also takes a pattern or a path, and answers for another unit.
	if !slices.ContainsFunc(strings.Fields(property["Names"]), func(unit string) bool { return plain(unit) == name+".service" }) {
		is.is, is.state, property["UnitFileState"] = down, "not known to systemd", ""
	}
	// These are the states `systemctl is-enabled` calls not enabled; not-found has none.
	switch property["UnitFileState"] {
	case "", "disabled", "linked", "linked-runtime", "masked", "masked-runtime", "bad":
	default:
		is.enabled = true
	}
	for line := range strings.Lines(failed) {
		if unit := strings.Fields(line); len(unit) > 0 {
			is.failed = append(is.failed, strings.TrimSuffix(unit[0], ".service"))
		}
	}
	return is, nil
}

// plain is a name as it is, which systemctl prints in quotes when it has a backslash.
func plain(name string) string {
	if bare, err := strconv.Unquote(name); err == nil {
		return bare
	}
	return name
}

// supervisord reads what `supervisorctl status <name>`, `supervisorctl avail` and `supervisorctl status` print.
func supervisord(name, status, avail, all string) (seen, error) {
	var is seen
	words := strings.Fields(status)
	if len(words) < 2 || strings.TrimSuffix(words[0], ":") != name {
		return is, fmt.Errorf("supervisord answers %q", status)
	}
	is.state = words[1]
	switch is.state {
	case "RUNNING":
		is.is = running
	case "STOPPED", "EXITED", "FATAL":
		is.is = down
	case "ERROR":
		is.is, is.state = down, "not known to supervisord"
	}
	for line := range strings.Lines(avail) {
		if program := strings.Fields(line); slices.Contains(program, "auto") && program[0] == name {
			is.enabled = true
		}
	}
	for line := range strings.Lines(all) {
		if program := strings.Fields(line); slices.Contains(program, "FATAL") {
			is.failed = append(is.failed, program[0])
		}
	}
	return is, nil
}
