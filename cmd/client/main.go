// Command client is a tiny gRPC client that calls the UserService through the
// gateway. It shows the CLIENT side of gRPC: a connection, a generated stub,
// deadlines, outgoing metadata, and reading response headers and status codes.
//
//	go run ./cmd/client                  # talk to Envoy on localhost:8080
//	go run ./cmd/client -timeout 100ms   # with LATENCY set on the server: DEADLINE_EXCEEDED
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	usersv1 "github.com/RashmikaMadaela/grpc-envoy-gateway/gen/go/users/v1"
)

func main() {
	addr := flag.String("addr", "localhost:8080", "gateway address (host:port)")
	timeout := flag.Duration("timeout", 2*time.Second, "deadline for each call")
	flag.Parse()

	// NewClient doesn't connect yet; the HTTP/2 connection is opened lazily on
	// the first call and then reused for every following call (multiplexing).
	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	// The stub: generated code that turns method calls into RPCs.
	client := usersv1.NewUserServiceClient(conn)

	// call wraps each RPC with a fresh deadline and some outgoing metadata.
	call := func(name string, fn func(ctx context.Context, opts ...grpc.CallOption) (any, error)) {
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		defer cancel()
		// Outgoing metadata = request headers. Envoy and the server can read these.
		ctx = metadata.AppendToOutgoingContext(ctx, "x-client", "grpc-envoy-gateway/cmd/client")

		var header metadata.MD // filled with the response headers
		resp, err := fn(ctx, grpc.Header(&header))
		meta := fmt.Sprintf("served-by=%s request-id=%s", first(header, "x-served-by"), first(header, "x-request-id"))
		if err != nil {
			st := status.Convert(err)
			fmt.Printf("%-12s ERROR code=%s msg=%q  (%s)\n", name, st.Code(), st.Message(), meta)
			return
		}
		fmt.Printf("%-12s OK    %v  (%s)\n", name, resp, meta)
	}

	call("ListUsers", func(ctx context.Context, o ...grpc.CallOption) (any, error) {
		return client.ListUsers(ctx, &usersv1.ListUsersRequest{}, o...)
	})
	call("GetUser(1)", func(ctx context.Context, o ...grpc.CallOption) (any, error) {
		return client.GetUser(ctx, &usersv1.GetUserRequest{Id: "1"}, o...)
	})
	call("GetUser(404)", func(ctx context.Context, o ...grpc.CallOption) (any, error) {
		return client.GetUser(ctx, &usersv1.GetUserRequest{Id: "404"}, o...)
	})
	call("CreateUser", func(ctx context.Context, o ...grpc.CallOption) (any, error) {
		return client.CreateUser(ctx, &usersv1.CreateUserRequest{Name: "Grace Hopper", Email: "grace@example.com"}, o...)
	})
	call("CreateUser!", func(ctx context.Context, o ...grpc.CallOption) (any, error) {
		return client.CreateUser(ctx, &usersv1.CreateUserRequest{Name: "Bad Email", Email: "nope"}, o...)
	})
}

func first(md metadata.MD, key string) string {
	if v := md.Get(key); len(v) > 0 {
		return v[0]
	}
	return "-"
}
