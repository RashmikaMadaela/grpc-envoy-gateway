package users

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	usersv1 "github.com/RashmikaMadaela/grpc-envoy-gateway/gen/go/users/v1"
)

// newClient starts a real gRPC server on an in-memory "bufconn" listener and
// returns a client connected to it. The full gRPC stack runs (HTTP/2 framing,
// protobuf encoding, status codes, deadlines) without opening a network port.
func newClient(t *testing.T, svc *Service) usersv1.UserServiceClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	usersv1.RegisterUserServiceServer(srv, svc)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return usersv1.NewUserServiceClient(conn)
}

func TestGetUser(t *testing.T) {
	c := newClient(t, NewService())
	ctx := context.Background()

	resp, err := c.GetUser(ctx, &usersv1.GetUserRequest{Id: "1"})
	if err != nil {
		t.Fatalf("GetUser(1): %v", err)
	}
	if got := resp.GetUser().GetName(); got != "Ada Lovelace" {
		t.Errorf("name = %q, want Ada Lovelace", got)
	}

	tests := []struct {
		id   string
		want codes.Code
	}{
		{"999", codes.NotFound},
		{"", codes.InvalidArgument},
	}
	for _, tt := range tests {
		_, err := c.GetUser(ctx, &usersv1.GetUserRequest{Id: tt.id})
		if got := status.Code(err); got != tt.want {
			t.Errorf("GetUser(%q) code = %v, want %v", tt.id, got, tt.want)
		}
	}
}

func TestCreateThenGetAndList(t *testing.T) {
	c := newClient(t, NewService())
	ctx := context.Background()

	created, err := c.CreateUser(ctx, &usersv1.CreateUserRequest{Name: "Grace Hopper", Email: "grace@example.com"})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	id := created.GetUser().GetId()

	got, err := c.GetUser(ctx, &usersv1.GetUserRequest{Id: id})
	if err != nil {
		t.Fatalf("GetUser(%s): %v", id, err)
	}
	if got.GetUser().GetEmail() != "grace@example.com" {
		t.Errorf("email = %q", got.GetUser().GetEmail())
	}

	list, err := c.ListUsers(ctx, &usersv1.ListUsersRequest{})
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if n := len(list.GetUsers()); n != 3 {
		t.Errorf("len(users) = %d, want 3", n)
	}
}

func TestCreateUserValidation(t *testing.T) {
	c := newClient(t, NewService())
	for _, req := range []*usersv1.CreateUserRequest{
		{Name: "", Email: "x@example.com"},
		{Name: "No Email", Email: "not-an-email"},
	} {
		_, err := c.CreateUser(context.Background(), req)
		if got := status.Code(err); got != codes.InvalidArgument {
			t.Errorf("CreateUser(%v) code = %v, want InvalidArgument", req, got)
		}
	}
}

// The client's deadline is shorter than the server's work, so the call fails
// with DEADLINE_EXCEEDED — and the server stops early because its ctx is cancelled.
func TestDeadlineExceeded(t *testing.T) {
	svc := NewService()
	svc.Latency = 500 * time.Millisecond
	c := newClient(t, svc)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.ListUsers(ctx, &usersv1.ListUsersRequest{})
	if got := status.Code(err); got != codes.DeadlineExceeded {
		t.Errorf("code = %v, want DeadlineExceeded", got)
	}
}
