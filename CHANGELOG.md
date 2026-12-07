# Changelog

All notable changes to `github.com/gokoda/core`. Versions follow [semantic versioning](https://semver.org); before v1, a minor version may change the API.

## v0.3.0 (2026-12-07)

Readable logs on a terminal.

### Added

- `LOG_FORMAT=pretty` (`log.NewPrettyHandler`): one aligned line per record, with colored levels, the `component` attribute in its own column, rounded durations (`29.8ms`), quoted values with spaces, and long or multi-line errors on indented lines. `NO_COLOR` turns colors off, as does output that isn't a terminal.
- `app.WithBanner(w, color)` prints the Gokoda ASCII banner with the service name, version, Go version and PID when `Run` starts. `gokoda.Service` and `app.New`'s default logger turn it on with the pretty format.
- `log.Config.Pretty()`, `Color()` and `Writer()`, and `log.IsTerminal`.

### Changed

- `LOG_FORMAT` defaults to `auto`: pretty when the output is a terminal, JSON otherwise. Services in containers, or with their output piped or redirected, still log JSON; a service run by hand in a terminal now logs pretty lines. Set `LOG_FORMAT=json` to keep JSON on a terminal. In the pretty format, `service` and `version` are left off each line, since the banner shows them.

## v0.2.0 (2026-12-07)

The domain carries no persistence detail.

### Changed

- `ddd.Root` and `ddd.Entity` no longer have `db` struct tags. Their fields keep the same private names (`id`, `version`, `createTime`, `updateTime`, `deleteTime`, `events`); porm v0.3.0 recognises both types and maps them as before, and can store an aggregate through a persistence record (`porm.Via`) so domain packages need neither tags nor porm.

### Upgrading

Use porm v0.3.0 or later with this release: earlier porm versions read the tags and would map `ddd.Root`'s events and lose its roles.

## v0.1.0 (2026-12-06)

First release.

- `gokoda`: assemble a service from modules, with field injection, fixed environment settings, and components started in dependency order.
- `di`: a typed container with constructor and field injection, auto-built service structs, and components handed to `app` in dependency order.
- `app`, `config`, `log`, `errs`, `health`, `retry`, `schedule`, `meta`: lifecycle, typed environment settings, contextual logging, error kinds mapped to HTTP and gRPC, health checks, backoff, recurring and singleton jobs, request metadata.
- `ddd`: aggregate root with private identity, version and create/update/delete times, recorded events with IDs and trace context, the `Repository` port, typed IDs, entities, value objects, rules and specifications.
- `event`: messages, the `Publisher` port, JSON encoding and a typed `Mux`.
- `money`: exact amounts in minor units with per-currency decimals and lossless splits.
