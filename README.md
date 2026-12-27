# plugin-service

The `service` check verb: whether a service runs where the check runs, whether it starts by itself, and whether
any service failed.

## What it provides

- `verb:service` — takes the `name` of a service, and `present`, which is `true` unless the check writes `false`.
  The check passes when the service runs and everything else it names holds, or, with `present: false`, when it
  is stopped, has failed, or does not exist and everything else it names holds.

| Field | What it says |
|---|---|
| `enabled` | whether the service starts by itself |
| `scope` | `system`, the default, or `user` for a service of the account the check runs as |
| `none_failed` | with `true`, that no service of that scope failed; the check names each one that did |
| `ignore` | services that `none_failed` does not count; only with `none_failed: true` |

A service that is starting or stopping is neither present nor absent. A check of it fails either way, so give it
a `retry` when the service needs a moment.

The verb asks systemd, or supervisord where systemd does not run, as in most containers. supervisord has one
manager for all its services, so `scope` changes nothing there. There `enabled` asks whether the program starts
by itself: `supervisorctl avail` lists it as `auto`, where `manual` means it does not. When neither answers, the check ends with an
error; that never counts as a stopped service.

## Use it

The verb is built into charly, so a check in a candy or a deployment names only the service:

```yaml
- check: the web server runs, and starts by itself
  service: {name: nginx, enabled: true}
  retry: {until: 30s}

- check: nothing on this machine failed
  service: {name: sshd, none_failed: true, ignore: [cups]}

- check: the installer's service is gone
  service: {name: first-boot, present: false, enabled: false}
```

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-service/plugin-service/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
