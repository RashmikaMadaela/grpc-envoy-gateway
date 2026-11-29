# 03 — Envoy explained

Read this next to [`envoy/envoy.yaml`](../envoy/envoy.yaml). Every concept below
maps to a block in that file.

## The mental model

Envoy is a **proxy**: it accepts connections from clients (*downstream*) and opens
connections to backends (*upstream*). Its configuration describes a pipeline:

```
 DOWNSTREAM                                                     UPSTREAM
 client ──► Listener ──► Filter chain ──► HCM ──► HTTP filters ──► Cluster ──► Endpoint
            (port)       (network         (HTTP    (router last)    (group of   (host:port)
                          filters, L4)     codec +                   hosts, LB,
                                           routes)                   health)
```

| Concept | One-line definition | In our file |
|---|---|---|
| **Listener** | A port Envoy accepts connections on | `gateway_listener` on `0.0.0.0:8080` |
| **Filter chain** | Ordered list of *network* (L4) filters for a connection | one chain |
| **HTTP connection manager (HCM)** | The network filter that speaks HTTP: parses requests, runs HTTP filters, routes | `envoy.filters.network.http_connection_manager` |
| **Route configuration** | Virtual hosts + routes: "which cluster gets this request?" | `gateway_routes` |
| **HTTP filters** | L7 middleware run on every request | only `router` (more later) |
| **Router filter** | The last HTTP filter; actually forwards the request upstream | `envoy.filters.http.router` |
| **Cluster** | A named set of interchangeable upstream hosts + how to reach them | `users_service` |
| **Endpoint** | One upstream host:port | `users:50051` |
| **Admin** | Envoy's own management HTTP API | `:9901` |

## Walking through `envoy.yaml`

### `admin`
Opens `:9901`. This is how you look *inside* a running Envoy — see "Admin
interface" below. It can also shut Envoy down or change log levels, so in
production it is bound to localhost or protected; we publish it for learning.

### `static_resources`
Everything here is fixed at startup. The alternative is `dynamic_resources`,
where Envoy fetches listeners/routes/clusters/endpoints from a management server
over gRPC — the **xDS** APIs (LDS, RDS, CDS, EDS). We build one in v0.8.0.

### `listeners[0]`
```yaml
address: { socket_address: { address: 0.0.0.0, port_value: 8080 } }
```
Bind on all interfaces, port 8080, inside the container. Compose maps the host's
8080 to it.

### The HTTP connection manager
```yaml
"@type": type.googleapis.com/envoy.extensions.filters.network.http_connection_manager.v3.HttpConnectionManager
```
Every Envoy extension is configured with a protobuf message; `@type` names it.
(Yes — Envoy's own config is defined in `.proto` files, and the YAML is just the
JSON form of those messages. The xDS control plane later sends the same
messages in binary.)

| Field | Why |
|---|---|
| `stat_prefix: gateway` | Names this HCM's stats: `http.gateway.downstream_rq_total`, … |
| `codec_type: AUTO` | Detect per connection: gRPC clients use HTTP/2 cleartext ("h2c", via *prior knowledge*), curl defaults to HTTP/1.1. Both accepted. |
| `generate_request_id: true` | Add an `x-request-id` UUID if the request has none, and forward it upstream |
| `always_set_request_id_in_response: true` | Echo it back so the client can quote it in bug reports |
| `access_log` | One line per request to stdout — format below |

### Access log format
```
"%REQ(:METHOD)% %REQ(:PATH)% %PROTOCOL%" http=%RESPONSE_CODE% grpc=%GRPC_STATUS%
flags=%RESPONSE_FLAGS% cluster=%UPSTREAM_CLUSTER% upstream=%UPSTREAM_HOST%
dur=%DURATION%ms req_id=%REQ(X-REQUEST-ID)%
```

`%RESPONSE_FLAGS%` is the most useful debugging field: it says *why Envoy itself*
failed or cut a request. `-` means none.

| Flag | Meaning | You'll see it when… |
|---|---|---|
| `NR` | No route matched | calling an unknown service (Lab 3) |
| `UH` | No healthy upstream host | backend stopped: DNS no longer returns it, the cluster is empty (Lab 2); or all hosts fail health checks (v0.3.0) |
| `UF` | Upstream connection failure | a host is still listed but refuses/drops the TCP connection (e.g. crashed in the seconds before the next DNS refresh) |
| `URX` | Upstream retry limit exceeded | retries exhausted (v0.4.0) |
| `UT` | Upstream request timeout | route timeout hit (Lab 4) |
| `DR` | Downstream remote reset | the *client* gave up, e.g. its deadline (Lab 4) |
| `DC` | Downstream connection termination | client connection closed |
| `RL` | Rate limited locally | v0.7.0 |

### `route_config`
```yaml
virtual_hosts:
  - name: api
    domains: ["*"]
    routes:
      - match: { prefix: "/users.v1.UserService/" }
        route: { cluster: users_service, timeout: 5s }
      - match: { prefix: "/grpc.reflection." }       → users_service
      - match: { prefix: "/grpc.health.v1.Health/" } → users_service
```

- **Virtual host**: groups routes by the `Host`/`:authority` header
  (`domains`). `*` = any host. With real domains you could serve
  `api.example.com` and `admin.example.com` from one listener.
- **Routes are evaluated top to bottom; first match wins.** Put specific
  matches before general ones.
- Match types: `prefix`, `path` (exact), `safe_regex`, plus header and query
  matchers (e.g. route on `content-type: application/grpc`).
- **gRPC routing = path prefix.** `/users.v1.UserService/` catches all three
  methods. You could route one method elsewhere with `path:
  "/users.v1.UserService/CreateUser"` above it.
- `timeout: 5s` — the **route timeout**: total time Envoy waits for the
  upstream's complete response. Default is 15s. For gRPC, Envoy reports a hit as
  `UNAVAILABLE: upstream request timeout` with flag `UT`. Streaming RPCs need
  `timeout: 0s` (disabled) plus an idle timeout instead — v0.5.0.
- **Reflection and health routes** are a teaching shortcut: with one backend
  they're unambiguous. With two services, `grpcurl list` through the gateway
  could only see whichever backend the route picks. Real gateways usually don't
  expose reflection; clients use the `.proto` files (or a descriptor set) instead.
- No match → Envoy answers itself. For a gRPC request it sends HTTP 200 +
  `grpc-status: 12` (UNIMPLEMENTED); for plain HTTP a 404.

### `http_filters`
```yaml
http_filters:
  - name: envoy.filters.http.router
```
HTTP filters run in order on the request (and reverse order on the response).
Every new gateway feature will be a filter inserted *before* `router`:
`jwt_authn` (auth), `local_ratelimit`, `grpc_json_transcoder` (REST↔gRPC),
`cors`, `grpc_web`, … The router must be last — it's the one that sends the
request upstream.

### `clusters[0]`

| Field | Why |
|---|---|
| `type: STRICT_DNS` | Resolve `users` via DNS (every ~5s by default); **every** returned IP becomes a host. Others: `STATIC` (fixed IPs), `LOGICAL_DNS` (use one IP per connection), `EDS` (endpoints pushed by a control plane) |
| `dns_lookup_family: V4_ONLY` | Docker's network is IPv4; avoids AAAA lookups |
| `lb_policy: ROUND_ROBIN` | Rotate through hosts. Others: `LEAST_REQUEST`, `RANDOM`, `RING_HASH`, `MAGLEV` (sticky by hash) |
| `connect_timeout: 1s` | Give up opening a TCP connection after 1s → flag `UF` |
| `http2_protocol_options: {}` | **Essential for gRPC.** Envoy talks HTTP/1.1 upstream by default; gRPC needs HTTP/2 (trailers, multiplexing). Forget this and every call fails. |
| `load_assignment` | The endpoints: `users:50051` |

Not configured yet (coming in v0.3.0): `health_checks` (active gRPC health
checks), `outlier_detection` (passively eject hosts that return errors),
`circuit_breakers` (cap concurrent requests/connections per cluster).

## Two connections, one request

```
client ══ HTTP/2 conn A ══► Envoy ══ HTTP/2 conn B ══► users
          (downstream)                (upstream, pooled)
```

Envoy **terminates** connection A and keeps a **pool** of connections to each
upstream host. Many client requests are multiplexed over a few upstream
connections. This is why Envoy can retry on a different host, apply timeouts,
or translate protocols — it's not a TCP pipe, it's a full HTTP/2 endpoint on
both sides.

## Why Envoy doesn't need our `.proto` (yet)

For plain gRPC proxying Envoy reads only HTTP/2 headers (`:path`,
`content-type`, `grpc-timeout`) and trailers (`grpc-status`). The protobuf body
is opaque bytes. It *will* need the schema in v0.6.0, when the
`grpc_json_transcoder` filter must convert JSON to protobuf — we'll compile the
protos into a *descriptor set* file for it.

## Admin interface (<http://localhost:9901>)

| Endpoint | What you learn |
|---|---|
| `/clusters` | Every upstream host, its health flags, active connections/requests, success/error counts |
| `/stats` | All counters/gauges. Try `/stats?filter=users_service` or `/stats?filter=http.gateway` |
| `/stats/prometheus` | The same, in Prometheus format (for dashboards) |
| `/config_dump` | The exact config Envoy is running (huge JSON — try `?resource=dynamic_active_clusters` later with xDS) |
| `/listeners` | Bound listeners |
| `/server_info` | Version, uptime, command-line options |
| `/ready` | `LIVE` when Envoy is ready to serve |
| `POST /logging?level=debug` | Change log level live — very chatty but shows each filter's decisions |

Useful stats to watch:

```
cluster.users_service.upstream_rq_total        requests sent to users
cluster.users_service.upstream_rq_timeout      route timeouts (UT)
cluster.users_service.upstream_cx_connect_fail connection failures (UF)
cluster.users_service.membership_healthy       healthy hosts
http.gateway.downstream_rq_total               requests received
http.gateway.no_route                          NR count
```

## Further reading

- Envoy docs → "Life of a Request" (architecture overview) — the canonical deep dive
- Envoy docs → "gRPC" (architecture overview) — bridging, transcoding, gRPC-Web
- Envoy docs → access log "format strings" and "response flags"
