# 04 — Hands-on labs

Learn by poking the running system. Each lab says what to run, what you should
see, and why. Start with:

```bash
make up && make smoke
```

Keep a second terminal following Envoy's access log:

```bash
docker compose logs -f envoy | grep -a '^\[20'
```

---

## Milestone v0.1.0 — one service behind the gateway

### Lab 1.1 — Explore the API with reflection

```bash
grpcurl -plaintext localhost:8080 list
grpcurl -plaintext localhost:8080 describe users.v1.UserService
grpcurl -plaintext localhost:8080 describe users.v1.User
```

You'll see the services/messages from `users.proto` — fetched **at runtime** from
the server via reflection, through Envoy. In the access log, each grpcurl call is
preceded by a `POST /grpc.reflection.v1.ServerReflection/ServerReflectionInfo`.

### Lab 1.2 — Make calls

```bash
grpcurl -plaintext localhost:8080 users.v1.UserService/ListUsers
grpcurl -plaintext -d '{"id":"1"}'  localhost:8080 users.v1.UserService/GetUser
grpcurl -plaintext -d '{"id":"99"}' localhost:8080 users.v1.UserService/GetUser
grpcurl -plaintext -d '{"name":"Linus","email":"linus@example.com"}' \
  localhost:8080 users.v1.UserService/CreateUser
make client
```

grpcurl converts your JSON to protobuf using the schema from reflection. Note the
`NotFound` error: in the access log it is `http=200 grpc=NotFound flags=-` —
a normal response as far as Envoy is concerned.

### Lab 1.3 — Headers and the request ID

```bash
grpcurl -plaintext -v -H 'x-request-id: my-trace-123' \
  localhost:8080 users.v1.UserService/ListUsers
docker compose logs users | grep my-trace-123
docker compose logs envoy | grep my-trace-123
```

`-v` prints response headers and trailers. Envoy kept *your* `x-request-id`
(it only generates one when missing), and both logs carry it. (An internet-facing
edge proxy would normally *replace* IDs from untrusted clients — see the HCM
options `use_remote_address` and `preserve_external_request_id`.) That's request
correlation — the seed of distributed tracing.

### Lab 1.4 — The backend is private

```bash
grpcurl -plaintext localhost:50051 list        # fails: connection refused
docker compose exec envoy sh -c 'getent hosts users'   # but Envoy can resolve it
```

Only the gateway is reachable from your machine. Now temporarily add
`ports: ["50051:50051"]` to `users` in `docker-compose.yml`, `make up`, and call
`localhost:50051` directly. Compare the response headers with and without the
gateway (no `x-request-id`, no `server: envoy`). Remove the port again afterwards.

### Lab 1.5 — A gRPC call by hand

gRPC is HTTP/2 + framed protobuf. Build `GetUserRequest{id:"1"}` yourself:

```
00            not compressed
00 00 00 03   message length = 3
0a 01 31      field 1 (wire type 2), length 1, "1"
```

```bash
printf '\x00\x00\x00\x00\x03\x0a\x01\x31' | curl -sv --http2-prior-knowledge \
  -X POST -H 'content-type: application/grpc' -H 'te: trailers' \
  --data-binary @- http://localhost:8080/users.v1.UserService/GetUser \
  --output - 2>&1 | grep -a '^[<>]'

printf '\x00\x00\x00\x00\x03\x0a\x01\x31' | curl -s --http2-prior-knowledge \
  -X POST -H 'content-type: application/grpc' -H 'te: trailers' \
  --data-binary @- http://localhost:8080/users.v1.UserService/GetUser --output - | xxd
```

Expect: `HTTP/2 200`, response headers, then **trailers** `grpc-status: 0` after
the body. The hex dump starts `00 00000024` (uncompressed, 36 bytes) followed by
the encoded `GetUserResponse` — you can read `Ada Lovelace` in it.

Try it: change `\x31` to `\x39` (id "9") and see `grpc-status: 5` (NOT_FOUND).

### Lab 2 — Kill the backend

```bash
docker compose stop users
grpcurl -plaintext -d '{"id":"1"}' localhost:8080 users.v1.UserService/GetUser
curl -s localhost:9901/clusters | grep users_service
curl -s localhost:9901/stats | grep users_service.membership
docker compose start users      # then retry the call after ~5s
```

Expect `Unavailable: no healthy upstream`, access-log flag `UH`, and
`membership_total: 0`. Docker's DNS stops returning a stopped container, so the
`STRICT_DNS` cluster becomes empty. After `start`, the next DNS refresh (≤5s)
adds the host back — no Envoy restart. Discovery is dynamic even with a "static" config.

### Lab 3 — No route

```bash
curl -si --http2-prior-knowledge -X POST -H 'content-type: application/grpc' \
  -H 'te: trailers' --data-binary '' http://localhost:8080/foo.v1.Nope/Call
curl -si http://localhost:8080/hello          # plain HTTP/1.1
curl -s localhost:9901/stats | grep no_route
```

The gRPC request gets HTTP 200 + `grpc-status: 12` (UNIMPLEMENTED); the plain HTTP
request gets a 404. Same decision (`flags=NR`), answered in each protocol's
language. (grpcurl can't do this test: it checks reflection first and refuses
client-side.)

### Lab 4 — Deadlines vs the gateway's route timeout

Make the service slow:

```bash
LATENCY=7s docker compose up -d users
```

**A. No client deadline; server 7s > route timeout 5s**

```bash
time grpcurl -plaintext localhost:8080 users.v1.UserService/ListUsers
```

After ~5s: `Unavailable: upstream request timeout`. Access log: `flags=UT
dur=5001ms`. **The gateway gave up.** Stat `upstream_rq_timeout` increments.

**B. Client deadline 1s**

```bash
go run ./cmd/client -timeout 1s
```

`DeadlineExceeded` after ~1s. Access log: `http=0 grpc=- flags=DR dur≈1000ms`.
**The client gave up** and reset the HTTP/2 stream (DR = downstream remote reset).
Envoy propagates the reset upstream, so `docker compose logs users` shows the
handler stopped after ~1s (not 7s) with `code=Canceled`. Why `Canceled` and not
`DeadlineExceeded`? The server *also* received the deadline (`grpc-timeout`
header), but the client's stream reset arrives a moment before the server's own
timer fires. Either way the server's `ctx` is done and it stops wasting work.

**C. Server 3s, client deadline 10s**

```bash
LATENCY=3s docker compose up -d users
go run ./cmd/client -timeout 10s
```

Succeeds in ~3s: both clocks are generous enough.

**Takeaway:** the effective limit is the *smallest* of client deadline and route
timeout. The route timeout protects the gateway from clients that set no deadline
at all. Reset with `LATENCY=0s docker compose up -d users`.

Bonus: in `envoy.yaml`, change `timeout: 5s` to `timeout: 2s`, `make up`, and
repeat A.

### Lab 5 — Read Envoy's mind

```bash
curl -s localhost:9901/clusters | grep users_service
curl -s 'localhost:9901/stats?filter=users_service'
curl -s 'localhost:9901/stats?filter=http.gateway'
curl -s localhost:9901/config_dump | less
curl -s -X POST 'localhost:9901/logging?level=debug'; make client; docker compose logs --tail 80 envoy
curl -s -X POST 'localhost:9901/logging?level=info'
```

At debug level you can follow one request through the HCM, the router, the
connection pool and back. Find the line where the route is matched.

### Lab 6 — Change the contract

1. Add `string role = 4;` to `User` in `users.proto`.
2. `make gen` — see the new `Role`/`GetRole()` in `gen/go/users/v1/users.pb.go`.
3. Set `Role` in `CreateUser`, `make test`, `make up`, call it.
4. Now try a breaking change — renumber `email = 3` to `email = 5` — and run
   `buf breaking --against '.git#branch=main'`. buf refuses. Revert.

---

Labs for later milestones are added here as each milestone lands.
