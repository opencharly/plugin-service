# DESIGN.md — plugin-service: the verb `service`

The umbrella `DESIGN.md` holds the laws and the rules general to every word. This file holds the design of
the `service` check verb, which this repository serves. Its rules have ids of their own, `D-SERVICE-<n>`.

**D-SERVICE-1 The `service` check verb observes whether a service runs where the check runs, whether it
starts by itself, and whether any service failed.** Its `name` names the service as the system calls it.
`present` is `true` unless the check writes `false`; the check passes when the service runs and everything
else it names holds, or, with `present: false`, when it is stopped, has failed, or does not exist and
everything else it names holds.

**D-SERVICE-2 `enabled` says whether the service starts by itself; `scope` is `system`, the default, or
`user` for a service of the account the check runs as.** `none_failed: true` says that no service of that
scope failed, and the check names each one that did; `ignore` lists services `none_failed` does not count,
and exists only with `none_failed: true`.

**D-SERVICE-3 A service that is starting or stopping is neither present nor absent.** A check of it fails
either way, so give it a `retry` when the service needs a moment.

**D-SERVICE-4 The verb asks systemd, or supervisord where systemd does not run, as in most containers.**
supervisord has one manager for all its services, so `scope` changes nothing there; `enabled` asks whether
the program starts by itself, which `supervisorctl avail` lists as `auto`, where `manual` means it does not.
When neither answers, the check ends with an error; that never counts as a stopped service.

## Shapes

`schema/service.cue` holds `#ServiceCheck`: the name, `#PresenceFields`, `enabled`, `scope`, `none_failed`
and `ignore`.
