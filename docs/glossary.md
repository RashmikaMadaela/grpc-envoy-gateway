# Glossary

| Term | Meaning |
|---|---|
| **ADS** | Aggregated Discovery Service — one gRPC stream carrying all xDS resource types (v0.8.0) |
| **Admin interface** | Envoy's built-in HTTP API on `:9901` (stats, clusters, config dump) |
| **API gateway** | Single entry point in front of services handling routing and edge concerns |
| **bufconn** | In-memory listener from grpc-go used in tests: real gRPC, no network |
| **Circuit breaker** | Cluster limit on concurrent connections/requests/retries so a slow backend can't take Envoy down with it |
| **Client stub** | Generated client type (`UserServiceClient`) whose methods perform RPCs |
| **Cluster** | Envoy: a named group of interchangeable upstream hosts plus LB/health settings |
| **Control plane** | The system that configures proxies (via xDS). Envoy itself is the *data plane* |
| **Deadline** | Absolute time after which the caller no longer wants the answer; sent as `grpc-timeout` |
| **Descriptor set** | A compiled binary form of `.proto` files (`FileDescriptorSet`), used by tools/Envoy that need the schema at runtime |
| **Downstream** | Envoy's view of the client side: whoever connects to Envoy |
| **EDS / CDS / LDS / RDS** | Endpoint / Cluster / Listener / Route Discovery Service — the xDS APIs |
| **Endpoint** | One upstream address (host:port) in a cluster |
| **Field number** | The integer after `=` in a proto field; its identity on the wire |
| **Filter chain** | Ordered list of network filters applied to a connection on a listener |
| **h2c** | HTTP/2 over cleartext TCP (no TLS). gRPC clients use it with *prior knowledge* |
| **HCM** | HTTP connection manager — Envoy's network filter that handles HTTP |
| **Health check (active)** | Envoy periodically calls each host (e.g. `grpc.health.v1.Health/Check`) and ejects failing ones |
| **HTTP filter** | L7 middleware inside the HCM (router, jwt_authn, ratelimit, transcoder…) |
| **Interceptor** | gRPC middleware wrapping each call (client or server side) |
| **Listener** | A port Envoy accepts connections on |
| **Metadata** | gRPC key/value headers (and trailers) sent alongside messages |
| **Multiplexing** | Many concurrent HTTP/2 streams (RPCs) over one TCP connection |
| **Outlier detection** | *Passive* health checking: eject hosts that return too many errors |
| **Protobuf** | Protocol Buffers — the IDL and binary encoding used by gRPC |
| **Reflection** | gRPC service that lets a server describe its own API at runtime |
| **Response flags** | Envoy access-log codes for why Envoy failed a request (`NR`, `UH`, `UF`, `UT`, `DR`, …) |
| **Route timeout** | Envoy's limit on the full upstream response time for a route |
| **Router filter** | Final HTTP filter; forwards the request to the chosen cluster |
| **Status code** | gRPC result code (0–16) sent in the `grpc-status` trailer |
| **STRICT_DNS** | Envoy cluster type: resolve a name periodically, each IP becomes a host |
| **Trailers** | HTTP/2 headers sent after the body; carry `grpc-status` |
| **Transcoding** | Converting between REST/JSON and gRPC/protobuf at the gateway (v0.6.0) |
| **Unary RPC** | One request message, one response message |
| **Upstream** | Envoy's view of the backend side: hosts Envoy connects to |
| **Virtual host** | Group of routes selected by the request's `Host`/`:authority` |
| **xDS** | Envoy's family of discovery APIs for dynamic configuration |
