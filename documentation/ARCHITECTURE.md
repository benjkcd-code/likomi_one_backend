# Architecture

Likomi One is a Go modular monolith. API and worker are separate processes built from one repository and one codebase. Modules share a deployment and PostgreSQL database for now; extraction into services is an operational decision, not a goal that justifies distributed-system complexity in advance.

## Current repository map

```text
cmd/
  api/main.go                         API process entry point
  worker/main.go                      Worker process entry point
internal/
  application/                        Process-level composition and lifecycle
  commun/                             Small, stable technical primitives
  modules/
    <module>/
      module.go                       Public module boundary / future composition
      domain/                         Business model and rules
      application/                    Use cases and their ports
      infrastructure/
        postgres/                      PostgreSQL adapters for this module
      transport/
        http/                          HTTP routes, handlers, and request DTOs
  plateforme/                         Shared technical adapters only
    base_de_donnees/                  pgxpool and generated sqlc package
    configuration/                    Environment configuration
    file_attente/                     Task queue abstractions
    journalisation/                   Structured logging
    observabilite/                    Telemetry integration
    serveur_http/                     Router, health checks, shared HTTP middleware
    stockage/                         Private file-storage port
bd/
  migrations/                         Ordered Goose migrations
  requetes/<module>/                  sqlc queries owned by a module
  database/schema.sql                 Existing mirror of the source schema
api/
  specification_openapi.yaml         Versioned REST/JSON contract
deploiement/
  Dockerfile.api
  Dockerfile.worker
  docker-compose.yml
  Caddyfile
tests/
  integration/                        Cross-package and PostgreSQL integration tests
  contrats/                            OpenAPI and compatibility checks
  charge/                              k6 load scenarios
documentation/
  decisions/                           Architecture decision records
```

The module folders already exist as documented skeletons. A missing implementation is not represented by an empty package or fake feature. The module-specific `domain`, `application`, `infrastructure/postgres`, and `transport/http` folders retain their README files until real code is approved.

## Module internals and dependency direction

```text
transport/http  ─────► application ─────► domain
                           ▲
                           │ implements ports
infrastructure/postgres ───┘
          │
          ├────────► plateforme/base_de_donnees (pgxpool, sqlc)
          └────────► external adapters as required

cmd/api, cmd/worker, internal/application (composition roots)
          └────────► module public boundaries + plateforme adapters

internal/commun ─────► standard library only (or tiny stable primitives)
```

- `domain/`: entities, value objects, invariants, domain errors, and only the events that the domain needs. It must not import Chi, pgx, sqlc, HTTP, or another module's private packages.
- `application/`: use cases, commands/queries, internal DTOs, ports needed by use cases, and transaction boundaries. It coordinates work but does not contain SQL or HTTP details.
- `infrastructure/`: implementations of module-owned ports, PostgreSQL repositories, external service clients, and storage adapters. It may depend on the domain/application abstractions and shared platform drivers.
- `transport/http/`: module-owned routes, handlers, input validation, and response mapping. Handlers call application ports/use cases, not repositories.
- `module.go`: the module's narrow public composition surface. It must not expose private repositories or domain internals for other modules to use directly.

The application depends inward on abstractions; infrastructure and transport implement/adapt those abstractions. The composition root is the only place that knows the concrete implementations of all modules.

## Cross-module dependency rules

1. A module never imports another module's `domain`, `application`, `infrastructure`, or `transport` package.
2. A consumer defines the port it needs in its own application layer. The provider implements a public contract; it does not expose its repository.
3. Cross-module DTOs are explicit, small contracts. Do not share persistence models or generated sqlc row types as public contracts.
4. No module imports another module's HTTP handlers or registers routes inside another module.
5. Avoid synchronous module-to-module chains and dependency cycles. For asynchronous work, use an explicit application-owned port; no broker or Redis is assumed.
6. `plateforme` and `commun` do not import business modules. Platform code handles technical concerns; business policy remains in modules.
7. `cmd/api`, `cmd/worker`, or the process composition package owns wiring. Do not hide module discovery in global registries.
8. A future service extraction should replace an explicit port with a remote adapter; it should not require importing private module internals.

The schema's foreign-key relationships do not automatically prescribe Go package imports. For example, a row that references a user or file is not permission to access that module's repository directly.

## Platform boundaries

`internal/plateforme/` currently contains configuration, pgx pool creation, structured logging, HTTP health routing, a storage port, a task-queue port, and an observability placeholder. These are technical capabilities, not a home for business use cases.

| Concern | Owner / location | Current state and boundary |
|---|---|---|
| Configuration | `plateforme/configuration/` | Implemented; environment parsing and technical validation only. |
| PostgreSQL | `plateforme/base_de_donnees/` | `pgxpool` creation is implemented; each module's adapter owns its SQL behavior. |
| Transactions | Port in the application layer that needs atomic work; adapter near `plateforme/base_de_donnees/` | No shared transaction manager exists yet. Add one only with a real atomic use case; do not let the domain depend on pgx transactions. |
| Logging | `plateforme/journalisation/` | Structured logger implemented. Avoid personal data, credentials, request bodies, and tokens in logs. |
| Observability | `plateforme/observabilite/` and process composition | HTTP instrumentation is present; exporters, collector, and worker instrumentation are not configured. |
| HTTP and middleware | `plateforme/serveur_http/` | Chi router, health checks, request ID, panic recovery, timeout, and request logging. Shared middleware belongs here; module-specific middleware stays in that module's `transport/http/`. |
| Authentication / sessions | Business ownership in `modules/identite/`; technical request context may later be shared | Phone OTP login, session issuance and authentication middleware are implemented. OTP delivery is provided through an application port and the SMS provider adapter; there is no password or account-recovery flow. |
| Authorization | Policy in the owning module's application/domain layer; enforcement at its use-case boundary; shared contract only in `commun/autorisation` | The shared package defines a fail-closed policy request/evaluator contract, not global role grants. An HTTP guard alone must not replace resource-level authorization. |
| Errors | Domain errors in the owning module; HTTP mapping in module transport or shared HTTP adapter | No stable shared error envelope is defined yet; centralize only after the API contract is agreed. |
| Validation | Module `transport/http/` for request shape; domain/application for invariants | No generic validation framework is warranted. |
| Asynchronous tasks | `plateforme/file_attente/` for technical queue contracts; owning module for handlers | Only the task repository interface exists; no durable queue or worker loop. |
| File storage | `plateforme/stockage/` port, called through the owning module | Interface only; no object-storage provider is configured. |

The task-queue and storage interfaces are extension points, not proof that durable infrastructure exists. Shared code must remain small and technical; business policies and lifecycle decisions stay in their modules.

## Process entry points

### `cmd/api`

Loads and validates configuration, initializes logging and the non-blocking pgx pool, builds the HTTP composition, registers module routes, adds process-level middleware/telemetry, starts `net/http`, and performs graceful shutdown. Database availability is checked by readiness, not by an eager startup ping. Business behavior does not belong in `main.go`.

The process exposes health endpoints, account creation, session authentication, phone OTP endpoints and the implemented module routes. eSMS credentials are injected at startup and never sent to clients.

### `cmd/worker`

Loads shared configuration, initializes only worker dependencies, registers explicitly implemented job handlers, runs the worker lifecycle, reports failures, and stops on a signal. It is not an HTTP server and must not copy API routing or middleware. The current worker only waits for cancellation because no business handler is registered.

## PostgreSQL and sqlc

- Goose files in `bd/migrations/` are immutable once applied. Keep the existing technical migration and the seven schema migrations; do not modify the source schema as part of architectural work.
- Current migration versions sort as `001`–`007`, then `00009` (version 9). The retained `00009_initialisation_technique.sql` contains only `SELECT 1` in each direction and creates no extension, schema, function, trigger, or table. It therefore has no schema dependency and runs after version 7. It is not the first migration despite the historical filename/version.
- The authoritative source remains `../likomi-one-main/database/schema.sql`. `bd/database/schema.sql` is an identical repository copy at the time of this audit; do not edit either as a substitute for reviewed migration changes.
- `sqlc.yaml` reads schema from `bd/migrations`, queries from `bd/requetes`, and emits the `pgx/v5` package under `internal/plateforme/base_de_donnees/genere`.
- Organize query files as `bd/requetes/<module>/<resource>.sql`, with sqlc `-- name:` annotations. Each module adapter owns and calls its queries. Keep generated persistence types inside adapters; do not use them as cross-module contracts.
- There are currently no query `.sql` files, so generation has no module query code to produce. Do not create speculative queries or repositories.
- Do not add business tables, password/OTP authentication, or schema invariants without explicit product/schema review.

## API contract

The source contract is `api/specification_openapi.yaml`; paths are versioned under `/api/v1` and use REST/JSON. An endpoint should be added to OpenAPI with its request, response, and error shapes as part of the same change that implements it. Generated API code is not currently configured.

## Security decisions

Authentication uses one-time phone codes stored as keyed hashes in `login_codes`; a successful verification issues the existing `auth_sessions` session. Password, password-reset and account-recovery flows are not implemented. Teacher administrative codes remain separate from authentication OTPs.

## Repository conventions

- Module and directory names use the existing lower-case `snake_case` names; Go package names remain short, lower-case, and match the module root.
- Go source and tests use descriptive French identifiers consistent with the existing codebase, standard Go formatting, and `_test.go` suffixes.
- SQL migration names use an ordered numeric prefix and a concise `snake_case` subject.
- SQL query names use sqlc annotations with stable operation names; one module owns each query file.
- Preserve the established language of each documentation file and keep technical identifiers and paths exact.
- Do not create empty implementation files. Add packages when a concrete interface, adapter, route, or test exists.
