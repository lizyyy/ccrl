package grpc_test

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"google.golang.org/grpc"

	grpctransport "github.com/go-kit/kit/transport/grpc"
	test "github.com/go-kit/kit/transport/grpc/_grpc_test"
	"github.com/go-kit/kit/transport/grpc/_grpc_test/pb"
)

const (
	hostPort string = "localhost:8002"
)

func TestNewClientNilReply(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected NewClient to panic when grpcReply is nil, but it did not")
		}
		msg, ok := r.(string)
		if !ok {
			t.Fatalf("expected string panic message, got %T: %v", r, r)
		}
		if want := "grpcReply must not be nil"; !strings.Contains(msg, want) {
			t.Fatalf("panic message should contain %q, got %q", want, msg)
		}
	}()

	grpctransport.NewClient(
		nil, "svc", "method",
		func(ctx context.Context, req interface{}) (interface{}, error) { return nil, nil },
		func(ctx context.Context, rep interface{}) (interface{}, error) { return nil, nil },
		nil, // nil grpcReply
	)
}

func TestNewClientTypedNilPointerReply(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected NewClient to panic when grpcReply is a typed nil pointer, but it did not")
		}
		msg, ok := r.(string)
		if !ok {
			t.Fatalf("expected string panic message, got %T: %v", r, r)
		}
		if want := "grpcReply must not be a nil pointer"; !strings.Contains(msg, want) {
			t.Fatalf("panic message should contain %q, got %q", want, msg)
		}
	}()

	grpctransport.NewClient(
		nil, "svc", "method",
		func(ctx context.Context, req interface{}) (interface{}, error) { return nil, nil },
		func(ctx context.Context, rep interface{}) (interface{}, error) { return nil, nil },
		(*pb.TestResponse)(nil), // typed nil pointer
	)
}

func TestNewClientValidReplyStruct(t *testing.T) {
	// Verify that a zero-value struct reply template is accepted.
	c := grpctransport.NewClient(
		nil, "svc", "method",
		func(ctx context.Context, req interface{}) (interface{}, error) { return nil, nil },
		func(ctx context.Context, rep interface{}) (interface{}, error) { return nil, nil },
		pb.TestResponse{},
	)
	if c == nil {
		t.Fatal("expected non-nil Client")
	}
}

func TestNewClientValidReplyPointer(t *testing.T) {
	// Verify that a non-nil pointer to a zero-value struct is still accepted.
	c := grpctransport.NewClient(
		nil, "svc", "method",
		func(ctx context.Context, req interface{}) (interface{}, error) { return nil, nil },
		func(ctx context.Context, rep interface{}) (interface{}, error) { return nil, nil },
		&pb.TestResponse{},
	)
	if c == nil {
		t.Fatal("expected non-nil Client")
	}
}

func TestGRPCClient(t *testing.T) {
	var (
		server  = grpc.NewServer()
		service = test.NewService()
	)

	sc, err := net.Listen("tcp", hostPort)
	if err != nil {
		t.Fatalf("unable to listen: %+v", err)
	}
	defer server.GracefulStop()

	go func() {
		pb.RegisterTestServer(server, test.NewBinding(service))
		_ = server.Serve(sc)
	}()

	cc, err := grpc.Dial(hostPort, grpc.WithInsecure())
	if err != nil {
		t.Fatalf("unable to Dial: %+v", err)
	}

	client := test.NewClient(cc)

	var (
		a   = "the answer to life the universe and everything"
		b   = int64(42)
		cID = "request-1"
		ctx = test.SetCorrelationID(context.Background(), cID)
	)

	responseCTX, v, err := client.Test(ctx, a, b)
	if err != nil {
		t.Fatalf("unable to Test: %+v", err)
	}
	if want, have := fmt.Sprintf("%s = %d", a, b), v; want != have {
		t.Fatalf("want %q, have %q", want, have)
	}

	if want, have := cID, test.GetConsumedCorrelationID(responseCTX); want != have {
		t.Fatalf("want %q, have %q", want, have)
	}
}
