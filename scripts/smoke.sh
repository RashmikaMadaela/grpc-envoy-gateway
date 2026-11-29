#!/usr/bin/env bash
# End-to-end smoke test: every call goes through the Envoy gateway on :8080.
set -euo pipefail

GW="${GW:-localhost:8080}"
SVC="users.v1.UserService"
pass=0; fail=0

ok()  { echo "  PASS  $1"; pass=$((pass+1)); }
bad() { echo "  FAIL  $1"; echo "$2" | sed 's/^/        /'; fail=$((fail+1)); }

# expect <description> <grep-pattern> <grpcurl args...>
expect() {
  local desc="$1" pattern="$2"; shift 2
  local out
  out="$(grpcurl -plaintext "$@" 2>&1 || true)"
  if grep -qE "$pattern" <<<"$out"; then ok "$desc"; else bad "$desc" "$out"; fi
}

echo "Waiting for gateway at $GW ..."
for _ in $(seq 1 30); do
  grpcurl -plaintext "$GW" list >/dev/null 2>&1 && break
  sleep 1
done

echo "Running checks:"
expect "reflection lists UserService"     "$SVC"                  "$GW" list
expect "ListUsers returns seeded users"   "Ada Lovelace"          "$GW" "$SVC/ListUsers"
expect "GetUser(1) found"                 "Ada Lovelace"          -d '{"id":"1"}' "$GW" "$SVC/GetUser"
expect "GetUser(999) -> NotFound"         "Code: NotFound"        -d '{"id":"999"}' "$GW" "$SVC/GetUser"
expect "CreateUser ok"                    "grace@example.com"     -d '{"name":"Grace","email":"grace@example.com"}' "$GW" "$SVC/CreateUser"
expect "CreateUser bad email -> InvalidArgument" "Code: InvalidArgument" -d '{"name":"X","email":"nope"}' "$GW" "$SVC/CreateUser"

# Unknown service: grpcurl would refuse client-side (reflection doesn't know it),
# so send a raw HTTP/2 gRPC request with curl. Envoy finds no route and, because
# the request is gRPC, replies HTTP 200 + grpc-status 12 (UNIMPLEMENTED).
out="$(curl -si --http2-prior-knowledge -X POST -H 'content-type: application/grpc' \
  -H 'te: trailers' --data-binary '' "http://$GW/foo.v1.Nope/Call" 2>&1 || true)"
if grep -q "grpc-status: 12" <<<"$out"; then
  ok "unknown service -> grpc-status 12 UNIMPLEMENTED (Envoy: no route)"
else
  bad "unknown service -> grpc-status 12 UNIMPLEMENTED (Envoy: no route)" "$out"
fi
expect "gateway adds x-request-id"        "x-request-id"          -v "$GW" "$SVC/ListUsers"
expect "backend sets x-served-by"         "x-served-by"           -v "$GW" "$SVC/ListUsers"

# The backend must be private: nothing should listen on the host's :50051.
if (exec 3<>/dev/tcp/localhost/50051) 2>/dev/null; then
  bad "users:50051 is NOT reachable from host" "port 50051 is open on localhost"
else
  ok "users:50051 is NOT reachable from host (only via gateway)"
fi

echo "Result: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
