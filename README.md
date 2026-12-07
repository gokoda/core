# Gokoda core

**Gokoda** = **Go** + **okada**, the motorbike taxi that gets you anywhere in Salone (Sierra Leone): quick, light, and through any traffic.

`github.com/gokoda/core` is the foundation of the Gokoda toolkit for building Go services with domain-driven design and event-driven patterns. It has no infrastructure dependencies; adapters for Postgres, Pulsar, Elasticsearch, Redis, gRPC and HTTP live in `github.com/gokoda/plug`, and the ORM in `github.com/gokoda/orm`.

```sh
go get github.com/gokoda/core
```

## Quick start

```go
var cfg struct{ Log log.Config }
config.MustLoad("PAYRUN", &cfg)                            // PAYRUN_LOG_LEVEL, …

a := app.New("payrun", app.WithLogger(log.New(cfg.Log)))
a.Add(app.Worker("relay", func(ctx context.Context) error {
	return relayOutbox(ctx)                                 // runs until shutdown
}))
if err := a.Run(context.Background()); err != nil {        // SIGINT/SIGTERM stop it
	os.Exit(1)
}
```

## Packages

| Package | What it gives you |
| --- | --- |
| `app` | Start components in order, stop them in reverse with a deadline; `app.Worker` for loops, `app.Fail(ctx, err)` for fatal errors, built-in readiness |
| `config` | Typed settings from environment variables; nested prefixes for adapter configs; secrets masked by `config.Describe` |
| `log` | `log/slog` with a logger in the context and request-scoped attributes (`log.With(ctx, "request_id", id)`) |
| `errs` | Error kinds (invalid, not found, conflict, precondition…) with safe messages and codes, mapped to HTTP and gRPC statuses |
| `schedule` | Recurring jobs as components: `Every`, `Daily`, no overlapping runs, one replica at a time with `Singleton` |
| `retry` | Retry with exponential backoff and jitter; retries only error kinds worth retrying |
| `health` | Concurrent health checks with timeouts, served by the HTTP and gRPC adapters |
| `gokoda` | Assembles a service from modules: `gokoda.New(name).Bind(...).Modules(...).Start()`, with field injection and components started in dependency order |
| `ddd` | Aggregate root with private id, version and create/update/delete times and no persistence tags, recorded events with IDs and trace IDs, a `Repository` port, typed IDs, entities, value objects, violations, rules and specifications |
| `di` | Optional DI container: constructors resolved by parameter type, `inject` field tags, components handed to `app` in dependency order |
| `event` | Event `Message`, the `Publisher` port, JSON encoding and a typed `Mux`, which is also an in-memory publisher |
| `meta` | Request ID and calling service carried in the context, added to logs, propagated by the HTTP and gRPC adapters |
| `money` | Exact amounts in minor units, per-currency decimals, and splits that never lose a cent |

There is no global state and no `init()` side effect. Build things with plain constructors and hand them to
`app.Add`, or let the optional `di` container call those same constructors for you.

## The Gokoda family

| Module | Purpose |
| --- | --- |
| `github.com/gokoda/core` | This module |
| `github.com/gokoda/plug` | Infrastructure adapters (`plug/pg`, `plug/http`, `plug/grpc-server`, `plug/grpc-client`, `plug/pulsar`, `plug/redis`, `plug/es`) |
| `github.com/gokoda/porm` | Light ORM on Postgres: typed repositories, persistence records for pure domain models, query builder, transactions, optimistic locking, tables from the models and the outbox |
| `github.com/gokoda/ids` | Sortable, prefixed IDs (`emp_01JF…`) |

## Changes

See [CHANGELOG.md](CHANGELOG.md).

## Licence

MIT. See [LICENSE](LICENSE).
