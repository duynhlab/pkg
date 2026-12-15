package grpcx

import (
	"context"
	"net"
	"runtime/pprof"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// End to end through NewServer: the otelgrpc stats handler must extract the
// incoming baggage before the label interceptor reads it.
func TestNewServer_K6RunLabelFromWireBaggage(t *testing.T) {
	t.Setenv(k6RunLabelEnv, "true")
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	srv, _ := NewServer(nil)
	srv.RegisterService(&grpc.ServiceDesc{
		ServiceName: "test.Labels",
		HandlerType: (*any)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Get",
			Handler: func(_ any, ctx context.Context, dec func(any) error, ic grpc.UnaryServerInterceptor) (any, error) {
				in := new(emptypb.Empty)
				if err := dec(in); err != nil {
					return nil, err
				}
				h := func(ctx context.Context, _ any) (any, error) {
					v, _ := pprof.Label(ctx, k6RunLabelName)
					return wrapperspb.String(v), nil
				}
				return ic(ctx, in, &grpc.UnaryServerInfo{FullMethod: "/test.Labels/Get"}, h)
			},
		}},
	}, struct{}{})
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx := metadata.AppendToOutgoingContext(t.Context(), "baggage", "k6.test_run_id=run3")
	out := new(wrapperspb.StringValue)
	if err := conn.Invoke(ctx, "/test.Labels/Get", &emptypb.Empty{}, out); err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if out.GetValue() != "run3" {
		t.Fatalf("label in handler = %q, want run3", out.GetValue())
	}
}
