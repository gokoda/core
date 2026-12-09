# Changelog

All notable changes to `github.com/gokoda/core`. Versions follow [semantic versioning](https://semver.org); before v1, a minor version may change the API.

## v0.7.1 (2026-12-09)

### Changed

- `log`: an attribute from the context (`log.With`, `meta.WithRequestID`…) is no longer written when the record already has its key, from the logger (`slog.Logger.With`, at the same group level) or from the call's own arguments. A logger enriched with `request_id` and a context carrying it now write it once, and an explicit argument wins over the context. A key set twice in the context uses the later value.

## v0.7.0 (2026-12-09)

### Added

- `config` loads pointer fields (`*bool`, `*int`, `*time.Duration`, pointers to `TextUnmarshaler` types…). A pointer stays nil when its variable is unset and has no default, so a setting can tell "false" from "not configured"; `Describe` shows nil as empty.

## v0.6.0 (2026-12-09)

### Added

- `discovery`: optional service discovery, for where DNS names don't reach (on Kubernetes, Docker Compose and Railway, `payroll:9090` targets keep working with nothing extra). `Endpoint` is one address of one instance of a service, for one protocol; servers announce theirs to a `Registry`, and clients watch a `Resolver` for the endpoints of the service they call. `plug/etcd` implements both, and the gRPC and HTTP servers and clients use them when a service has a registry.
- `discovery.Memory`, both ports in memory, for tests; `discovery.Feed`, the latest-list-wins channel behind `Watch`, for implementations.
- `discovery.AdvertiseAddr` works out the address to register from the listener's: an explicit advertise address wins, a wildcard host becomes this machine's IPv4 address (or global IPv6 address, as on Railway). `discovery.InstanceID` names this process.

## v0.5.0 (2026-12-07)

### Added

- `ENVIRONMENT` names where a service runs, such as `prod`. It is only a label: it appears in the start-up banner (`env prod`) and as `environment` on every log line (left off pretty lines, like the service and version), and `plug/telemetry` reports it. It changes no behaviour.
- `app.WithEnvironment(name)` and `App.Environment()`; `gokoda.Binder.Environment()` for modules.

## v0.4.1 (2026-12-07)

### Fixed

- Pretty logs: the component column is 16 characters wide and widens to fit the longest component name logged, up to 24, so `pulsar-publisher` and the like line up with the other components. Longer names still push the message right instead of being cut.

## v0.4.0 (2026-12-07)

Ports for choosing each event's topic and encoding, implemented by the new `github.com/gokoda/plug/events`.

### Added

- `event.Encoder`, `event.Decoder` and `event.Router`: one-method ports for encoding recorded events (porm uses an Encoder when the service provides one), decoding received messages, and picking a message's topic.
- `event.WithDecoder` for `NewMux`: the Mux decodes each message once and routes it by the decoded event's name, so a service can decode another service's messages (protobuf, for example) into its own event types. Messages the decoder doesn't know fall back to JSON by message name.
- `event.ErrSkip`: an Encoder or Decoder returns it to drop an event without failing.
- `event.NewMessage(env, data)` builds a message with the envelope's ID, key, time and headers around already-encoded data; `Marshal` uses it.
- `Message.Topic`: the topic a message was received from, set by consumers.
- `di.Optional[T]` constructor parameters, filled when `T` is provided and empty otherwise, and `di.Some` to build one.

### Changed

- `event.NewMux` takes optional `MuxOption`s; `event.NewMux()` is unchanged.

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
