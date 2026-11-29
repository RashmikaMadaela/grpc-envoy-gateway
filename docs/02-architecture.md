# 02 — Architecture

## Why put a gateway in front of services?

Without a gateway every client must know every service's address, and every
service must re-implement TLS, auth, rate limits, logging, retries and so on.

An **API gateway** is a single entry point that sits at the edge:

```
                without                                  with a gateway
  client ─► users:50051                       client ─► gateway :8080 ─► users
  client ─► products:50052                                          └─► products
  client ─► orders:50053                                            └─► orders
  (each service exposed, each does TLS/auth/…)    (services private; edge concerns in one place)
```

What the gateway owns ("edge concerns"):

| Concern | Milestone |
|---|---|
| One public address, routing to private services | v0.1.0 ✅, v0.2.0 |
| Load balancing across replicas, health checks | v0.3.0 |
| Timeouts, retries | v0.1.0 (timeout) ✅, v0.4.0 |
| Protocol translation (REST/JSON ↔ gRPC) | v0.6.0 |
| Rate limiting, authentication | v0.7.0 |
| Request IDs, access logs, metrics | v0.1.0 ✅ |

What it should **not** own: business logic. The gateway knows paths and headers,
never what a "user" is.

Envoy is a popular choice because it is fast, speaks HTTP/2 and gRPC natively,
exposes rich stats, and can be reconfigured live through an API (xDS) — the basis
of service meshes like Istio.

## v0.1.0 components

```mermaid
flowchart LR
  subgraph host["Your machine"]
    grpcurl["grpcurl / go run ./cmd/client"]
    browser["browser → admin UI"]
  end
  subgraph net["Docker network: grpc-envoy-gateway_default"]
    envoy["envoy<br/>:8080 API<br/>:9901 admin"]
    users["users (Go)<br/>:50051<br/>not published"]
  end
  grpcurl -- "gRPC / HTTP/2 h2c<br/>localhost:8080" --> envoy
  browser -- "HTTP localhost:9901" --> envoy
  envoy -- "gRPC / HTTP/2<br/>DNS name 'users'" --> users
```

| Piece | Code | Role |
|---|---|---|
| Contract | `proto/users/v1/users.proto` | Defines the API; source of generated code |
| users service | `cmd/users`, `internal/users`, `internal/server` | Business logic, health, reflection, logs |
| Gateway | `envoy/envoy.yaml` (baked into `envoy/Dockerfile`) | Entry point, routing, timeouts, request IDs, access log |
| Orchestration | `docker-compose.yml` | Runs both, private network, DNS |
| Demo client | `cmd/client` | Shows the client side of gRPC |

## Life of a request

`go run ./cmd/client` calling `GetUser("404")`:

```mermaid
sequenceDiagram
  autonumber
  participant C as Client (cmd/client)
  participant E as Envoy :8080
  participant DNS as Docker DNS
  participant U as users :50051

  Note over E,DNS: at startup and every ~5s (STRICT_DNS)
  E->>DNS: resolve "users"
  DNS-->>E: 172.18.0.2

  C->>C: stub encodes GetUserRequest{id:"404"} → protobuf
  C->>E: HTTP/2 POST /users.v1.UserService/GetUser<br/>grpc-timeout: ~2s, x-client: …
  E->>E: HTTP connection manager: add x-request-id
  E->>E: route table: prefix /users.v1.UserService/ → cluster users_service
  E->>E: router: pick host (round-robin), start 5s timeout
  E->>U: HTTP/2 POST … + x-request-id
  U->>U: interceptor logs request_id, sets x-served-by
  U->>U: handler: not in map → status NotFound
  U-->>E: headers (x-served-by) + trailers grpc-status: 5
  E-->>C: same, + x-request-id echoed
  E->>E: write access log line (grpc=NotFound)
  C->>C: status.Convert(err).Code() == NotFound
```

Things to notice:

- **Two connections, two "sides".** Client↔Envoy is *downstream*; Envoy↔users
  is *upstream*. They are separate HTTP/2 connections; Envoy terminates one and
  originates the other. That's what lets it add headers, enforce timeouts, and
  balance load.
- **Envoy never decodes the protobuf body.** It routes on `:path` and copies
  bytes through.
- **Errors are not failures for Envoy.** `NotFound` is a normal response
  (HTTP 200 + `grpc-status: 5`); Envoy just logs `grpc=NotFound`. Envoy-generated
  failures have a *response flag* (`UT`, `NR`, `UH`…) — see chapter 03.

## Service discovery

How does Envoy know where `users` is? Docker Compose gives every service a DNS
name on the project network. The cluster uses `type: STRICT_DNS` with address
`users`, so Envoy resolves it periodically and treats **every IP** returned as an
endpoint. Scale to three replicas (`docker compose up --scale users=3`) and DNS
returns three IPs — Envoy load-balances across them with no config change.
(We'll do exactly this with `products` in v0.3.0.)

In Kubernetes the same idea uses Service DNS names; in the final milestone we
replace DNS with our own control plane that *pushes* endpoints to Envoy (EDS).

## Security boundary

Only Envoy publishes ports. `users` has no `ports:` in compose, so the only path
to it is through the gateway — the smoke test verifies `localhost:50051` is
closed. In production you'd also terminate TLS at Envoy (and often use mTLS
between Envoy and services); we keep plaintext for learning.

## Where we're heading

```mermaid
flowchart LR
  c1["gRPC clients"] --> E
  c2["REST / browser clients"] --> E
  subgraph E["Envoy gateway"]
    direction LR
    jwt["jwt_authn"] --> rl["local_ratelimit"] --> tc["grpc_json_transcoder"] --> r["router"]
  end
  r --> users["users"]
  r --> p1["products #1"]
  r --> p2["products #2"]
  cp["Go xDS control plane"] -. "ADS: listeners, routes,<br/>clusters, endpoints" .-> E
```
