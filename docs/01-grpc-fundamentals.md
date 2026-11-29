# 01 — gRPC fundamentals

This chapter explains gRPC from the contract down to the bytes on the wire, using
this repo's code. Keep [`proto/users/v1/users.proto`](../proto/users/v1/users.proto)
open while you read.

## 1. What problem gRPC solves

With a typical REST API you design URLs and JSON shapes by hand, document them
separately (OpenAPI), and each client hand-writes HTTP calls and JSON parsing.
Nothing forces client and server to agree.

**gRPC is an RPC (Remote Procedure Call) framework.** You declare *functions* and
*types* in a contract file, then generate code for both sides:

```
users.proto ──buf generate──► server interface  (you implement it)
                         └──► client stub       (you call it like a local function)
```

The client calls `client.GetUser(ctx, req)` as if it were local; generated code
serializes the request, sends it over HTTP/2, and decodes the response.

|  | REST + JSON | gRPC |
|---|---|---|
| Contract | Optional (OpenAPI) | Required (`.proto`) |
| Payload | JSON text | Protobuf binary (smaller, faster to parse) |
| Transport | HTTP/1.1 or 2 | HTTP/2 only |
| Streaming | Awkward (SSE, WebSockets) | Built in, both directions |
| Browser support | Native | Needs a proxy (gRPC-Web) or transcoding |
| Errors | HTTP status codes | 17 gRPC status codes |
| Human-debuggable | `curl` | Needs tools (`grpcurl`) |

That last two rows are exactly why a **gateway** is useful: it can expose gRPC
services to the outside world in friendlier forms (later milestones add REST
transcoding).

## 2. Protocol Buffers (protobuf)

Protobuf is the *interface definition language* **and** the *binary encoding*.

```proto
message User {
  string id = 1;      // <type> <name> = <field number>;
  string name = 2;
  string email = 3;
}
```

Key rules:

- **Field numbers are the identity of a field on the wire**, not names. Renaming a
  field is safe; changing or reusing a number breaks every existing client.
  (`buf breaking` detects this.)
- **proto3 has no "required"**. An unset field decodes as its zero value
  (`""`, `0`, `false`, empty list). That's why our handlers validate input
  themselves and return `INVALID_ARGUMENT`.
- **Unknown fields are skipped**, so an old client can talk to a newer server that
  added fields. This is how gRPC APIs evolve without versions breaking.
- `repeated` = list; nested messages, enums, maps and `oneof` also exist.

### How a message becomes bytes

Each field is written as a *tag* followed by a value. The tag packs
`(field_number << 3) | wire_type`. Strings use wire type 2 ("length-delimited").

`GetUserRequest{id: "1"}`:

```
0a        tag: field 1, wire type 2  → (1<<3)|2 = 0x0a
01        length: 1 byte
31        the byte '1'
```

Three bytes. The equivalent JSON `{"id":"1"}` is ten. No field names are sent —
both sides know them from the contract.

## 3. From `.proto` to Go code

`buf generate` produces two files in `gen/go/users/v1/`:

| File | Contains | You use it to… |
|---|---|---|
| `users.pb.go` | Go structs (`User`, `GetUserRequest`, …) with getters and (un)marshalling | build and read messages |
| `users_grpc.pb.go` | `UserServiceClient` interface + `NewUserServiceClient()`; `UserServiceServer` interface; `UnimplementedUserServiceServer`; `RegisterUserServiceServer()` | call or implement the service |

- **Server side** ([internal/users/service.go](../internal/users/service.go)):
  a struct that embeds `UnimplementedUserServiceServer` and implements
  `GetUser`, `ListUsers`, `CreateUser`. [cmd/users/main.go](../cmd/users/main.go)
  calls `RegisterUserServiceServer`, which tells the gRPC server
  "paths starting `/users.v1.UserService/` go to this struct".
- **Client side** ([cmd/client/main.go](../cmd/client/main.go)):
  `grpc.NewClient(addr)` creates a connection; `NewUserServiceClient(conn)` wraps
  it in a typed stub.

Never edit generated code. Change the `.proto` and run `make gen`.

## 4. The four kinds of RPC

| Kind | Proto | Shape | Example use |
|---|---|---|---|
| Unary | `rpc A(Req) returns (Res)` | 1 request → 1 response | Get / Create |
| Server streaming | `rpc A(Req) returns (stream Res)` | 1 → many | Watch price updates |
| Client streaming | `rpc A(stream Req) returns (Res)` | many → 1 | Bulk upload |
| Bidirectional | `rpc A(stream Req) returns (stream Res)` | many ↔ many | Chat, negotiation |

v0.1.0 uses unary only. Streaming arrives in milestone v0.5.0 — and it works
through Envoy unchanged, because on the wire *every* gRPC call is already a
stream of framed messages (unary is just a stream of exactly one each way).

## 5. What a call looks like on the wire

gRPC is a convention on top of **HTTP/2**. One RPC = one HTTP/2 *stream*
(many streams share one TCP connection — "multiplexing").

```
REQUEST
  HEADERS   :method       POST
            :path         /users.v1.UserService/GetUser   ← /<package>.<Service>/<Method>
            :authority    localhost:8080
            content-type  application/grpc
            te            trailers
            grpc-timeout  1999m                            ← the deadline (only if set)
            x-client      …                                ← your metadata
  DATA      00 | 00 00 00 03 | 0a 01 31                    ← framed protobuf message

RESPONSE
  HEADERS   :status       200
            content-type  application/grpc
            x-served-by   …                                ← response metadata
  DATA      00 | 00 00 00 24 | 0a 22 0a 01 31 12 0c …      ← framed protobuf message
  TRAILERS  grpc-status   0                                ← the real result (0 = OK)
            grpc-message  …                                ← error text, if any
```

**Message framing** — every message is prefixed with 5 bytes:

```
[1 byte: compressed? 0/1][4 bytes: big-endian length][protobuf bytes]
```

**Status lives in trailers.** HTTP/2 can send headers *after* the body
("trailers"). gRPC puts the result there because a streaming server only knows
whether it succeeded once it has finished sending. Consequence: **HTTP 200 does not
mean success** in gRPC — you must read `grpc-status`. If a call fails before any
message is sent, the server (or Envoy) may send a *trailers-only* response where
`grpc-status` appears in the first and only HEADERS frame.

You can see all of this yourself — Lab 1.5 in [04-labs.md](04-labs.md) builds a
request by hand with `printf` and `curl`.

### Why the path matters so much

Because every call is `POST /<package>.<Service>/<Method>`, a proxy can route
gRPC by **path prefix** without understanding protobuf at all. That's how our
Envoy config routes: `prefix: "/users.v1.UserService/"`. Envoy only needs the
`.proto` schema if it must *read or rewrite the body* (e.g. JSON↔protobuf
transcoding, milestone v0.6.0).

## 6. Status codes

Errors are a **code** + **message** (+ optional typed details). Clients branch on
the code, never on the message text.

| # | Code | Typical meaning | Who produces it here |
|---|---|---|---|
| 0 | OK | Success | |
| 1 | CANCELLED | Caller cancelled | server side, when the client gives up and resets the stream (Lab 4B) |
| 2 | UNKNOWN | Unmapped error | a Go `error` returned without `status` |
| 3 | INVALID_ARGUMENT | Bad input | `CreateUser` validation |
| 4 | DEADLINE_EXCEEDED | Deadline passed | client deadline, `Latency` |
| 5 | NOT_FOUND | No such entity | `GetUser("999")` |
| 6 | ALREADY_EXISTS | Duplicate | |
| 7 | PERMISSION_DENIED | Authenticated but not allowed | |
| 8 | RESOURCE_EXHAUSTED | Quota / rate limit | Envoy rate limit (v0.7.0) |
| 9 | FAILED_PRECONDITION | Wrong state for operation | |
| 10 | ABORTED | Concurrency conflict | |
| 11 | OUT_OF_RANGE | Past valid range | |
| 12 | UNIMPLEMENTED | Method/service doesn't exist | Envoy "no route", unimplemented RPC |
| 13 | INTERNAL | Server bug | |
| 14 | UNAVAILABLE | Try again later | Envoy: backend down / route timeout |
| 15 | DATA_LOSS | Unrecoverable corruption | |
| 16 | UNAUTHENTICATED | No/invalid credentials | JWT filter (v0.7.0) |

`UNAVAILABLE` is the one code that is generally **safe to retry** — which is why
Envoy's retry policy (v0.4.0) retries on it.

In Go: return `status.Error(codes.NotFound, "…")` on the server; on the client,
`status.Code(err)` / `status.Convert(err)`.

## 7. Metadata (headers)

Metadata = key/value pairs sent as HTTP/2 headers (request) or headers/trailers
(response). Use it for cross-cutting data — auth tokens, request IDs, tracing —
not for business data (that belongs in messages).

- Client: `metadata.AppendToOutgoingContext(ctx, "x-client", "…")`
- Server: `metadata.FromIncomingContext(ctx)`; send headers with `grpc.SetHeader`
- Client reads response headers with the `grpc.Header(&md)` call option

In this repo: Envoy *adds* `x-request-id`; the server's interceptor *logs* it and
*adds* `x-served-by`; the client *prints* both.

## 8. Deadlines

A deadline is "the latest time I still care about the answer". Always set one.

```go
ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
defer cancel()
resp, err := client.GetUser(ctx, req)
```

- The client sends the remaining time as the `grpc-timeout` header.
- The server's `ctx` gets that deadline. Well-behaved handlers stop work when
  `ctx.Done()` fires ([`simulateLatency`](../internal/users/service.go) does).
- If one service calls another, passing the same `ctx` **propagates** the
  deadline down the chain — nobody keeps working on an answer nobody wants.
- When it expires the client gets `DEADLINE_EXCEEDED` locally, even if the
  network is silent.

A gateway adds a *second* clock: Envoy's **route timeout**. Lab 4 shows which one
wins and what each looks like.

## 9. Interceptors, health and reflection

- **Interceptors** = middleware around every call (logging, auth, metrics).
  See `loggingInterceptor` in [internal/server/server.go](../internal/server/server.go).
- **Health service** (`grpc.health.v1.Health/Check`) = a standard RPC that answers
  SERVING / NOT_SERVING. Envoy uses it for active health checks (v0.3.0). On
  shutdown we flip to NOT_SERVING first so traffic drains before we exit.
- **Reflection** = the server describes its own services and message types at
  runtime. `grpcurl` uses it to turn your JSON into protobuf; you can see its
  `ServerReflectionInfo` calls in Envoy's access log before each grpcurl call.
  Production services often disable reflection.

## Check yourself

1. What HTTP path does `products.v2.CatalogService.Search` use?
2. You rename `email` to `email_address` but keep `= 3`. Do old clients break? What if you keep the name and change it to `= 4`?
3. Envoy returns HTTP 200. Did the call succeed?
4. Why can Envoy route gRPC without the `.proto` file, and when does that stop being true?
5. Which status code would you retry automatically, and why not `INVALID_ARGUMENT`?

<details><summary>Answers</summary>

1. `POST /products.v2.CatalogService/Search`.
2. Rename: no — the number is what's on the wire. Renumber: yes — old clients send field 3, the server now ignores it.
3. Not necessarily — check `grpc-status` in the trailers.
4. Routing only needs the `:path` header. It stops being true when Envoy must read or transform the body (transcoding, field-level validation).
5. `UNAVAILABLE` — transient, the request probably didn't execute. `INVALID_ARGUMENT` will fail identically every time.
</details>
