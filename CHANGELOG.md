# Changelog

All notable changes to `github.com/gokoda/core`. Versions follow [semantic versioning](https://semver.org); before v1, a minor version may change the API.

## Unreleased (planned v0.2.0)

The domain carries no persistence detail.

### Changed

- `ddd.Root` and `ddd.Entity` no longer have `db` struct tags. Their fields keep the same private names (`id`, `version`, `createTime`, `updateTime`, `deleteTime`, `events`); porm v0.3.0 recognises both types and maps them as before, and can store an aggregate through a persistence record (`porm.Via`) so domain packages need neither tags nor porm.

### Upgrading

Use porm with persistence records (unreleased, planned v0.3.0) or later with this release: earlier porm versions read the tags and would map `ddd.Root`'s events and lose its roles.

## v0.1.0 (2026-12-06)

First release.

- `gokoda`: assemble a service from modules, with field injection, fixed environment settings, and components started in dependency order.
- `di`: a typed container with constructor and field injection, auto-built service structs, and components handed to `app` in dependency order.
- `app`, `config`, `log`, `errs`, `health`, `retry`, `schedule`, `meta`: lifecycle, typed environment settings, contextual logging, error kinds mapped to HTTP and gRPC, health checks, backoff, recurring and singleton jobs, request metadata.
- `ddd`: aggregate root with private identity, version and create/update/delete times, recorded events with IDs and trace context, the `Repository` port, typed IDs, entities, value objects, rules and specifications.
- `event`: messages, the `Publisher` port, JSON encoding and a typed `Mux`.
- `money`: exact amounts in minor units with per-currency decimals and lossless splits.
