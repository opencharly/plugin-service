# plugin-service — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md), and the `service` word's of this repository's
> [`DESIGN.md`](DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the verb or its manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/service.cue`.
- `/charly-check:check` — before a check is written or run.

## The init system's answer is read, never its exit status alone

*Enforces: C3 (D-SERVICE-4).* **When:** you change how the verb looks at a service. **Do:** let
`systemctl is-system-running` say whether systemd runs the place, and read the state of a service from the text.
`supervisorctl status` ends with 4 both for an unknown program and for a supervisord it cannot reach, and
`systemctl is-active` fails both for a stopped service and without systemd. **Done when:**
`TestSupervisordRunsTheServicesWhereSystemdDoesNot` and `TestThePluginAnswersAnErrorWhenNothingWasSeen` pass.
*Detail:* `/charly-internals:plugin`.

## The schema is the one source of the input

*Enforces: C4 (D-SERVICE-1, D-SERVICE-2).* **When:** you change what a check may write under `service`.
**Do:** edit `#ServiceCheck` in `schema/service.cue` and run `go test ./params -update`, which writes
`params/cue_types_gen.go`. `#ServiceCheck` describes the value under the word, never the word as a key, and
none of the check's own fields, such as `run_as`, `timeout` and `retry`: they are `spec`'s, the same for
every verb. **Done when:** `TestTheSchemaTakesANameAndWhatTheServiceDoes` has a case for the change, and
`go test ./...` passes without `-update`. *Detail:* `/charly-internals:go`, `/charly-check:check`.

## The gate

Before a push, run the commands of every class the change has, in this repository's root.

| Change class | Command |
|---|---|
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...` |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the verb does and how a check uses it.
- `schema/service.cue` — the input the verb takes.
