// Package server contains the boilerplate every gRPC service in this repo
// shares: listening on a port, health checking, reflection, request logging
// and graceful shutdown. Each service only supplies a "register" function.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

// Config describes one gRPC service process.
type Config struct {
	// Name is used in logs (e.g. "users").
	Name string
	// Port to listen on. Defaults to $PORT, then 50051.
	Port string
	// ServiceNames are the fully-qualified gRPC service names (e.g.
	// "users.v1.UserService") reported as SERVING by the health service.
	ServiceNames []string
	// Register attaches the service implementation(s) to the gRPC server.
	Register func(*grpc.Server)
}

// Run starts the server and blocks until SIGINT/SIGTERM, then shuts down gracefully.
func Run(cfg Config) error {
	if cfg.Port == "" {
		cfg.Port = envOr("PORT", "50051")
	}
	host, _ := os.Hostname()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", cfg.Name, "host", host)

	// A gRPC server is just a TCP listener speaking HTTP/2. No TLS here: inside
	// the private Docker network the gateway talks plaintext HTTP/2 ("h2c").
	lis, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		return err
	}

	// Interceptors are gRPC's middleware: they wrap every call.
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(loggingInterceptor(logger, host)))
	cfg.Register(srv)

	// Standard health service (grpc.health.v1.Health). Load balancers and
	// Envoy's active health checks call Check() to see whether we're SERVING.
	// "" means "the server as a whole".
	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	for _, name := range cfg.ServiceNames {
		hs.SetServingStatus(name, healthpb.HealthCheckResponse_SERVING)
	}
	healthpb.RegisterHealthServer(srv, hs)

	// Server reflection lets tools like grpcurl ask the server "what services
	// and messages do you have?" at runtime, so they work without the .proto.
	reflection.Register(srv)

	// Graceful shutdown: on SIGTERM (what `docker stop` sends) first report
	// NOT_SERVING so health checkers stop sending traffic, then let in-flight
	// RPCs finish before exiting.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		logger.Info("shutting down")
		hs.Shutdown()
		srv.GracefulStop()
	}()

	logger.Info("listening", "port", cfg.Port)
	if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return err
	}
	return nil
}

// loggingInterceptor logs one line per RPC and adds an "x-served-by" response
// header so you can see which backend instance answered (useful once we run
// several replicas behind Envoy).
func loggingInterceptor(logger *slog.Logger, host string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		// gRPC "metadata" = HTTP/2 headers. Envoy generates an x-request-id for
		// every request; logging it lets us correlate gateway and service logs.
		var requestID string
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if v := md.Get("x-request-id"); len(v) > 0 {
				requestID = v[0]
			}
		}

		// Response headers must be set before the handler sends its response.
		_ = grpc.SetHeader(ctx, metadata.Pairs("x-served-by", host))

		resp, err := handler(ctx, req)

		// Health checks would flood the log; skip them.
		if !strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			logger.Info("rpc",
				"method", info.FullMethod,
				"code", status.Code(err).String(),
				"duration", time.Since(start).Round(time.Microsecond),
				"request_id", requestID,
			)
		}
		return resp, err
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
