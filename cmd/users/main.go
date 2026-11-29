// Command users runs the users.v1.UserService gRPC server.
//
// Environment:
//
//	PORT     listen port (default 50051)
//	LATENCY  artificial delay per call, e.g. "2s" (default 0) — for timeout labs
package main

import (
	"log"
	"os"
	"time"

	"google.golang.org/grpc"

	usersv1 "github.com/RashmikaMadaela/grpc-envoy-gateway/gen/go/users/v1"
	"github.com/RashmikaMadaela/grpc-envoy-gateway/internal/server"
	"github.com/RashmikaMadaela/grpc-envoy-gateway/internal/users"
)

func main() {
	svc := users.NewService()
	if v := os.Getenv("LATENCY"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			log.Fatalf("invalid LATENCY %q: %v", v, err)
		}
		svc.Latency = d
	}

	err := server.Run(server.Config{
		Name:         "users",
		ServiceNames: []string{usersv1.UserService_ServiceDesc.ServiceName},
		Register: func(s *grpc.Server) {
			// Generated function: tells the gRPC server "requests whose path
			// starts with /users.v1.UserService/ go to svc".
			usersv1.RegisterUserServiceServer(s, svc)
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
