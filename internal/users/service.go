// Package users implements users.v1.UserService (see proto/users/v1/users.proto).
package users

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	usersv1 "github.com/RashmikaMadaela/grpc-envoy-gateway/gen/go/users/v1"
)

// Service is an in-memory implementation of the generated UserServiceServer
// interface. The generated code defines WHAT methods exist; we write HOW they work.
type Service struct {
	// Embedding Unimplemented... is required by protoc-gen-go-grpc. If a new
	// RPC is added to the proto but not implemented here, it returns
	// codes.Unimplemented instead of failing to compile.
	usersv1.UnimplementedUserServiceServer

	// Latency adds an artificial delay to every call. It exists only so you can
	// experiment with deadlines and timeouts (see docs/04-labs.md).
	Latency time.Duration

	mu     sync.RWMutex // gRPC handles each call on its own goroutine, so guard shared state
	users  map[string]*usersv1.User
	order  []string // insertion order, so ListUsers is stable
	nextID int
}

// NewService returns a Service seeded with two users.
func NewService() *Service {
	s := &Service{users: make(map[string]*usersv1.User)}
	s.addLocked("Ada Lovelace", "ada@example.com")
	s.addLocked("Alan Turing", "alan@example.com")
	return s
}

// GetUser returns one user or a NOT_FOUND status.
func (s *Service) GetUser(ctx context.Context, req *usersv1.GetUserRequest) (*usersv1.GetUserResponse, error) {
	if err := s.simulateLatency(ctx); err != nil {
		return nil, err
	}
	// Getters (GetId) are nil-safe: they return the zero value on a nil message.
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[req.GetId()]
	if !ok {
		// gRPC errors carry a status CODE (machine-readable) and a message
		// (human-readable). Clients branch on the code, never on the text.
		return nil, status.Errorf(codes.NotFound, "user %q not found", req.GetId())
	}
	return &usersv1.GetUserResponse{User: u}, nil
}

// ListUsers returns every user in creation order.
func (s *Service) ListUsers(ctx context.Context, _ *usersv1.ListUsersRequest) (*usersv1.ListUsersResponse, error) {
	if err := s.simulateLatency(ctx); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*usersv1.User, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.users[id])
	}
	return &usersv1.ListUsersResponse{Users: out}, nil
}

// CreateUser validates input and stores a new user.
func (s *Service) CreateUser(ctx context.Context, req *usersv1.CreateUserRequest) (*usersv1.CreateUserResponse, error) {
	if err := s.simulateLatency(ctx); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.GetName())
	email := strings.TrimSpace(req.GetEmail())
	if name == "" {
		return nil, status.Error(codes.InvalidArgument, "name is required")
	}
	if !strings.Contains(email, "@") {
		return nil, status.Error(codes.InvalidArgument, "email must contain '@'")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return &usersv1.CreateUserResponse{User: s.addLocked(name, email)}, nil
}

// addLocked stores a user. The caller must hold s.mu (or be the constructor).
func (s *Service) addLocked(name, email string) *usersv1.User {
	s.nextID++
	u := &usersv1.User{Id: strconv.Itoa(s.nextID), Name: name, Email: email}
	s.users[u.Id] = u
	s.order = append(s.order, u.Id)
	return u
}

// simulateLatency waits for s.Latency, but gives up as soon as the caller's
// context is done. This is how deadlines work in gRPC: the client's deadline
// travels to the server in the `grpc-timeout` header, gRPC turns it into
// ctx's deadline, and well-behaved handlers stop work when ctx is cancelled.
func (s *Service) simulateLatency(ctx context.Context) error {
	if s.Latency <= 0 {
		return nil
	}
	select {
	case <-time.After(s.Latency):
		return nil
	case <-ctx.Done():
		return status.FromContextError(ctx.Err()).Err()
	}
}
