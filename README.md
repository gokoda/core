# Gokoda core

**Gokoda** = **Go** + **okada**, the motorbike taxi that gets you anywhere in Salone (Sierra Leone): quick, light, and through any traffic.

`gokoda.dev/core` is the foundation of the Gokoda toolkit for building Go services with domain-driven design and event-driven patterns. It has no infrastructure dependencies; adapters for Postgres, Pulsar, Elasticsearch, Redis, gRPC and HTTP live in `gokoda.dev/plug`, and the ORM in `gokoda.dev/orm`.

```sh
go get gokoda.dev/core
```

## Packages

| Package | What it gives you |
| --- | --- |
| `app` | Start and stop components in order, with graceful shutdown on SIGINT/SIGTERM |
| `config` | Load typed settings from environment variables |
| `log` | Structured logging on top of `log/slog` |
| `errs` | Error kinds (not found, invalid, conflict…) that map cleanly to gRPC and HTTP codes |
| `ddd` | Aggregate root and domain event building blocks |
| `money` | Exact amounts in minor units (cents), so rounding never drifts |

## Example

```go
package main

import (
	"context"

	"gokoda.dev/core/app"
	"gokoda.dev/core/log"
)

func main() {
	logger := log.New(log.Options{Service: "payrun-service"})

	a := app.New(logger)
	a.Add(app.Func("http", startHTTP, stopHTTP))

	if err := a.Run(context.Background()); err != nil {
		logger.Error("stopped with error", "err", err)
	}
}
```

## The Gokoda family

| Module | Purpose |
| --- | --- |
| `gokoda.dev/core` | This module |
| `gokoda.dev/plug` | Infrastructure adapters (`plug/pg`, `plug/http`, `plug/grpc-server`, `plug/grpc-client`, `plug/pulsar`, `plug/redis`, `plug/es`) |
| `gokoda.dev/orm` | Light ORM on Postgres: typed repositories, query builder, transactions, optimistic locking and the outbox |
| `gokoda.dev/ids` | ID generation |

## Licence

MIT. See [LICENSE](LICENSE).
