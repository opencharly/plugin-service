package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
)

type check = map[string]any

// programs puts shell scripts in front of the venue's own programs.
func programs(t *testing.T, scripts map[string]string) {
	t.Helper()
	bin := t.TempDir()
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func ask(t *testing.T, plugin pb.CharlyClient, name string, with check) (said string, passed bool, failed string) {
	t.Helper()
	input := check{"name": name, "present": true, "scope": "system"}
	for k, v := range with {
		input[k] = v
	}
	seen, failed := plugintest.Check(t.Context(), t, plugin, "service", input, check{"run_as": "daemon"})
	return seen.Stdout + seen.Stderr, seen.ExitStatus == 0, failed
}

type trial struct {
	name string
	with check
	want string // "" passes, and any other text is what the failed check says
}

func run(t *testing.T, trials []trial) {
	t.Helper()
	venue := plugintest.NewVenue("")
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	for _, c := range trials {
		said, passed, failed := ask(t, plugin, c.name, c.with)
		if failed != "" || passed != (c.want == "") || !strings.Contains(said, c.want) {
			t.Errorf("%s %v: %q, error %q; want %q", c.name, c.with, said, failed, c.want)
		}
		if asked := venue.Asked(); len(asked) != 1 || asked[0].Run_as != "daemon" || asked[0].Identity != "" {
			t.Errorf("the venue was asked for %+v, want one command as daemon in the check's own venue", asked)
		}
	}
}

// These are answers of supervisorctl 4 and its exit statuses, for five programs of one configuration.
const (
	supervisorctl = `case "$1 $2" in
"avail ") printf '%s\n' 'broken                           in use    auto      999:999' 'manual                           in use    manual    999:999' 'slow                             in use    auto      999:999' 'web                              in use    auto      999:999' 'web-2                            in use    manual    999:999';;
"status ") printf '%s\n' "$broken" "$manual" "$slow" "$web" "$web2"; exit 3;;
"status broken") echo "$broken"; exit 3;;
"status manual") echo "$manual"; exit 3;;
"status slow") echo "$slow";;
"status web") echo "$web";;
"status web-2") echo "$web2"; exit 3;;
*) echo "$2: ERROR (no such process)"; exit 4;;
esac`
	states = `broken='broken                           FATAL     Exited too quickly (process log may have details)'
manual='manual                           STOPPED   Not started'
slow='slow                             STARTING  '
web='web                              RUNNING   pid 1577513, uptime 0:00:02'
web2='web-2                            EXITED    Dec 24 04:08 PM'
`
	offline = "echo offline; exit 1" // systemctl in a place that systemd does not run
)

func TestSupervisordRunsTheServicesWhereSystemdDoesNot(t *testing.T) {
	programs(t, map[string]string{"systemctl": offline, "supervisorctl": states + supervisorctl})
	run(t, []trial{
		{"web", check{"enabled": true}, ""},
		{"web", check{"scope": "user"}, ""}, // supervisord has one manager for every scope
		{"web", check{"present": false}, "web is RUNNING"},
		{"web", check{"enabled": false}, "enabled: it starts by itself: true"},
		{"web", check{"none_failed": true}, "none_failed: broken failed"},
		{"web", check{"none_failed": true, "ignore": []string{"broken"}}, ""},
		{"web-2", check{}, "web-2 is EXITED"},
		{"web-2", check{"present": false, "enabled": false}, ""},
		{"manual", check{"present": false, "enabled": false}, ""},
		{"manual", check{"present": false, "enabled": true}, "enabled: it starts by itself: false"},
		{"broken", check{}, "broken is FATAL"},
		{"broken", check{"present": false}, ""},
		{"slow", check{}, "slow is STARTING"},
		{"slow", check{"present": false}, "slow is STARTING"},
		{"nosuch", check{}, "nosuch is not known to supervisord"},
		{"nosuch", check{"present": false, "enabled": false}, ""},
	})
}

func TestSystemdRunsTheServicesOfAMachine(t *testing.T) {
	programs(t, map[string]string{"systemctl": `case "$*" in
is-system-running) echo degraded; exit 1;;
"--system show "*web.service) printf 'Names=web.service\nLoadState=loaded\nActiveState=active\nUnitFileState=enabled\n';;
"--system show "*reload.service) printf 'Names=reload.service\nLoadState=loaded\nActiveState=reloading\nUnitFileState=static\n';;
"--system show "*slow.service) printf 'Names=slow.service\nLoadState=loaded\nActiveState=activating\nUnitFileState=disabled\n';;
"--system show "*refresh.service) printf 'Names=refresh.service\nLoadState=loaded\nActiveState=refreshing\nUnitFileState=enabled\n';;
"--system show "*off.service) printf 'Names=off.service\nLoadState=loaded\nActiveState=inactive\nUnitFileState=disabled\n';;
"--system show "*linked.service) printf 'Names=linked.service\nLoadState=loaded\nActiveState=inactive\nUnitFileState=linked\n';;
"--system show "*linked-runtime.service) printf 'Names=linked-runtime.service\nLoadState=loaded\nActiveState=inactive\nUnitFileState=linked-runtime\n';;
"--system show "*masked-runtime.service) printf 'Names=masked-runtime.service\nLoadState=loaded\nActiveState=inactive\nUnitFileState=masked-runtime\n';;
"--system show "*bad.service) printf 'Names=bad.service\nLoadState=loaded\nActiveState=inactive\nUnitFileState=bad\n';;
"--system show "*broken.service) printf 'Names=broken.service\nLoadState=loaded\nActiveState=failed\nUnitFileState=masked\n';;
"--user show "*mine.service) printf "Names=mine.service\nLoadState=loaded\nActiveState=${XDG_RUNTIME_DIR:+active}\nUnitFileState=enabled\n";;
"--system show "*getty@tty1.service) printf 'Names=autovt@tty1.service getty@tty1.service\nLoadState=loaded\nActiveState=failed\nUnitFileState=enabled\n';;
"--system show "*'\'*) printf '%s\n' 'Names="a\\x2db.service"' LoadState=loaded ActiveState=active;;
"--system show "*absent.service) printf 'Names=absent.service\nLoadState=not-found\nActiveState=inactive\n';;

"--system show "*'*'*) printf 'Names=other.service\nLoadState=loaded\nActiveState=active\nUnitFileState=enabled\n';;
*" show "*) printf 'LoadState=not-found\nActiveState=inactive\nUnitFileState=\n';;
"--system list-units --failed "*) printf 'broken.service loaded failed failed A broken one\ngetty@tty1.service loaded failed failed Getty\n';;
esac`, "supervisorctl": "echo web FATAL"})
	t.Setenv("XDG_RUNTIME_DIR", "")
	run(t, []trial{
		{"web", check{"enabled": true}, ""},
		{"web", check{"present": false}, "web is active"},
		{"web", check{"scope": "user"}, "web is not known to systemd"},
		{"mine", check{"scope": "user", "none_failed": true}, ""},
		{"reload", check{"enabled": true}, ""},
		{"refresh", check{"enabled": true}, ""},                // refreshing is active
		{"off", check{"present": false, "enabled": false}, ""}, // disabled starts by itself: false
		{"linked", check{"present": false, "enabled": false}, ""},
		{"linked-runtime", check{"present": false, "enabled": false}, ""},
		{"masked-runtime", check{"present": false, "enabled": false}, ""},
		{"bad", check{"present": false, "enabled": false}, ""},
		{"slow", check{}, "slow is activating"},
		{"slow", check{"present": false}, "slow is activating"},
		{"broken", check{}, "broken is failed"},
		{"broken", check{"present": false, "enabled": false}, ""},
		{"absent", check{}, "absent is not known to systemd"}, // a not-found unit that names itself
		{"nosuch", check{}, "nosuch is not known to systemd"},
		{"nosuch", check{"present": false, "enabled": false}, ""},
		{"nosuch", check{"present": false, "enabled": true}, "it starts by itself: false"},
		{"web", check{"none_failed": true}, "none_failed: broken, getty@tty1 failed"},
		{"web", check{"none_failed": true, "ignore": []string{"broken"}}, "none_failed: getty@tty1 failed"},
		{"getty@tty1", check{"present": false, "enabled": true}, ""},
		{"web", check{"none_failed": true, "ignore": []string{"broken", "getty@tty1"}}, ""},
		{`a\x2db`, check{}, ""},
		{"*", check{}, "* is not known to systemd"}, // nor a pattern
		{"*", check{"present": false, "enabled": true}, "it starts by itself: false"},
		{"*", check{"present": false, "none_failed": true}, "none_failed: broken, getty@tty1 failed"},
		{"x; echo; exit", check{"present": false}, ""}, // a name is never a command
	})
}

func TestTheRealSystemdIsRead(t *testing.T) {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		t.Skip("systemd does not run this machine")
	}
	run(t, []trial{
		{"systemd-journald", check{"enabled": true}, ""},
		{"systemd-journald", check{"present": false}, "systemd-journald is active"},
		{"systemd-journa*", check{}, "is not known to systemd"},
		{"--help", check{"present": false}, ""},
		{"charly-absent", check{"present": false, "enabled": false}, ""},
	})
}

func TestThePluginAnswersAnErrorWhenNothingWasSeen(t *testing.T) {
	absent := check{"present": false}
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue(""))
	if said, _, failed := ask(t, plugin, "web", check{"ignore": []string{"broken"}}); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("ignore alone: %q, error %q", said, failed)
	}
	closed := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue("venue shell does not serve exec"))
	if said, _, failed := ask(t, closed, "web", absent); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("without exec: %q, error %q", said, failed)
	}
	if seen, failed := plugintest.Check(t.Context(), t, closed, "port", check{"name": "web"}, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v, error %q", seen, failed)
	}
	for why, scripts := range map[string]map[string]string{
		"no supervisord": {"systemctl": offline, "supervisorctl": "echo 'unix:///run/supervisor.sock no such file'; exit 4"},
		"not allowed":    {"systemctl": offline, "supervisorctl": "echo \"error: <class 'PermissionError'>, [Errno 13] Permission denied\"; exit 1"},
		"no programs":    {"systemctl": offline, "supervisorctl": `[ "$1" = avail ] && exit 1; echo web STOPPED`},
		"no states":      {"systemctl": offline, "supervisorctl": `[ "$1 $2" = "status " ] && exit 4; echo web STOPPED`},
		"no manager":     {"systemctl": `[ "$1" = is-system-running ] && echo running || { echo no bus >&2; exit 1; }`},
		"no list":        {"systemctl": `case "$*" in is-*) echo running;; *show*) echo Names=web.service; echo ActiveState=inactive;; *) exit 1;; esac`},
		"no state":       {"systemctl": `case "$*" in is-*) echo running;; esac`},
		"foreign status": {"systemctl": offline, "supervisorctl": `case "$1 $2" in "status web") echo "something STOPPED"; exit 0;; *) exit 0;; esac`},
		"short status":   {"systemctl": offline, "supervisorctl": `case "$1 $2" in "status web") echo "web"; exit 0;; *) exit 0;; esac`},
	} {
		t.Run(why, func(t *testing.T) {
			programs(t, scripts)
			if said, _, failed := ask(t, plugin, "web", absent); !strings.HasPrefix(failed, "unavailable: web: ") {
				t.Errorf("%q, error %q", said, failed)
			}
		})
	}
	withoutPrograms(t)
	if said, _, failed := ask(t, plugin, "web", absent); !strings.HasPrefix(failed, "unavailable: web: ") {
		t.Errorf("without an init system: %q, error %q", said, failed)
	}
}

// withoutPrograms leaves the venue its shell alone.
func withoutPrograms(t *testing.T) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	for _, name := range []string{"bash", "sh"} {
		if err := os.Symlink(bash, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func TestSupervisordIsAskedWhereThereIsNoSystemctl(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue(""))
	withoutPrograms(t)
	bin := os.Getenv("PATH")
	if err := os.WriteFile(filepath.Join(bin, "supervisorctl"), []byte("#!"+bin+"/sh\n"+states+supervisorctl+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if said, passed, failed := ask(t, plugin, "web", check{"enabled": true}); !passed || failed != "" {
		t.Errorf("%q, error %q", said, failed)
	}
}

func TestAnEmptyLineNamesNoService(t *testing.T) {
	is, err := systemd("web", "Names=web.service\nActiveState=active\n", "\n")
	if err != nil || len(is.failed) != 0 {
		t.Errorf("systemd: %+v, %v", is, err)
	}
	is, err = supervisord("web", "web RUNNING\n", "\n", "\n")
	if err != nil || is.enabled || len(is.failed) != 0 {
		t.Errorf("supervisord: %+v, %v", is, err)
	}
}

// Output the verb does not understand is an error, never a state.
func TestOutputThatIsNotUnderstoodIsAnError(t *testing.T) {
	for _, output := range []string{"", "systemd\n", "systemd\nX=1\n--\n", "supervisord\nweb RUNNING\n", "other\n--\n--\n"} {
		if _, err := read("web", output); err == nil {
			t.Errorf("%q is read", output)
		}
	}
	if _, err := systemd("web", "Names=web.service\n", ""); err == nil {
		t.Errorf("no ActiveState is read")
	}
}
