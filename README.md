# grpc-envoy-gateway

A learning project: a minimal **gRPC API gateway** built with **Envoy** and **Go**,
grown one feature at a time. Each milestone is a tagged, runnable step with docs
and hands-on labs, so the git history reads like a tutorial.

```
 grpcurl / Go client ──HTTP/2──► Envoy :8080 ──HTTP/2──► users (Go gRPC, private)
                                 admin :9901
```

## Quickstart

Requires Go 1.27+, Docker with Compose. See [docs/00-setup.md](docs/00-setup.md).

```bash
make tools   # buf, protoc-gen-go, protoc-gen-go-grpc, grpcurl → ~/go/bin
make test    # unit tests
make up      # start Envoy + users
make smoke   # 10 end-to-end checks through the gateway
make client  # demo Go client
grpcurl -plaintext localhost:8080 list
make down
```

## Learn

| Read | What you'll learn |
|---|---|
| [01 — gRPC fundamentals](docs/01-grpc-fundamentals.md) | protobuf, code generation, call types, the wire format, status codes, metadata, deadlines |
| [02 — Architecture](docs/02-architecture.md) | why a gateway, components, life of a request, service discovery |
| [03 — Envoy explained](docs/03-envoy-explained.md) | listeners, HCM, routes, clusters, response flags, admin — mapped to `envoy/envoy.yaml` |
| [04 — Labs](docs/04-labs.md) | break things and watch: hand-made gRPC calls, dead backends, timeouts vs deadlines |
| [Glossary](docs/glossary.md) | all the terms in one place |

## Repository layout

```
proto/users/v1/users.proto   API contract (source of truth)
gen/go/                      generated Go code (make gen)
cmd/users/                   users gRPC server
cmd/client/                  demo client (deadlines, metadata, status codes)
internal/server/             shared bootstrap: health, reflection, logging, graceful shutdown
internal/users/              UserService implementation + tests
envoy/                       gateway config + image
docker-compose.yml           envoy + users on a private network
scripts/smoke.sh             end-to-end checks
docs/                        learning material
```

## Roadmap

| Version | Milestone | Concepts |
|---|---|---|
| **v0.1.0** | users service behind Envoy | protobuf, unary RPC, listener → route → cluster, request IDs, timeouts |
| v0.2.0 | products service, path-based routing | multiple services, route ordering |
| v0.3.0 | replicas | load balancing, active gRPC health checks, outlier detection |
| v0.4.0 | resilience | retries, retry budgets, deadlines vs timeouts |
| v0.5.0 | streaming | server, client and bidirectional streams through a proxy |
| v0.6.0 | REST → gRPC transcoding | `google.api.http`, descriptor sets |
| v0.7.0 | edge protection | rate limiting, JWT auth, observability |
| v0.8.0 | Go xDS control plane | dynamic config, ADS, EDS |
