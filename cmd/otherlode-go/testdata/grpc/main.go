package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	_ "unsafe"

	_ "go.otherlode.dev/go/otherlode"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"example.com/grpcapp/pb"
)

//go:linkname otherlodeHits google.golang.org/grpc.otherlodeHits
var otherlodeHits [8192]uint64

type codec struct{}

func (codec) Marshal(v any) ([]byte, error) { return *(v.(*[]byte)), nil }
func (codec) Unmarshal(b []byte, v any) error {
	*(v.(*[]byte)) = append([]byte(nil), b...)
	return nil
}
func (codec) Name() string { return "app-raw" }

func init() { encoding.RegisterCodec(codec{}) }

type impl struct{}

func start(name string, opts ...grpc.ServerOption) (*grpc.Server, func() *grpc.ClientConn) {
	s := grpc.NewServer(opts...)
	lis := bufconn.Listen(1 << 20)
	dial := func() *grpc.ClientConn {
		go s.Serve(lis)
		cc, err := grpc.NewClient("passthrough:///"+name, grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			panic(err)
		}
		return cc
	}
	return s, dial
}

func call(cc *grpc.ClientConn, method string) error {
	in, out := []byte("x"), []byte(nil)
	return cc.Invoke(context.Background(), method, &in, &out, grpc.CallContentSubtype("app-raw"))
}

func stream(cc *grpc.ClientConn, method string) error {
	st, err := cc.NewStream(context.Background(), &grpc.StreamDesc{ServerStreams: true, ClientStreams: true}, method, grpc.CallContentSubtype("app-raw"))
	if err != nil {
		return err
	}
	in, out := []byte("x"), []byte(nil)
	if err := st.SendMsg(&in); err != nil {
		return err
	}
	st.CloseSend()
	return st.RecvMsg(&out)
}

func times(n int, f func() error) {
	for range n {
		if err := f(); err != nil {
			fmt.Println("error", err)
		}
	}
}

func main() {
	s1, dial1 := start("one")
	s2, dial2 := start("two")
	pb.RegisterSvcServer(s1, &impl{})
	pb.RegisterSvcServer(s2, &impl{})
	alias := pb.Svc_ServiceDesc
	alias.ServiceName = "app.v1.Alias"
	s1.RegisterService(&alias, &impl{})
	grpc_health_v1.RegisterHealthServer(s1, health.NewServer())
	reflection.Register(s1)
	s1.RegisterService(pb.Desc("app.v1.Bare", []string{"M"}, nil), nil)
	s1.RegisterService(pb.Desc("app.v1.St*r", []string{"M"}, nil), &impl{})
	s1.RegisterService(pb.Desc("app.v1.{id}", []string{"M"}, nil), &impl{})
	var conc []string
	for k := range 8 {
		conc = append(conc, fmt.Sprintf("K%d", k))
	}
	s1.RegisterService(pb.Desc("app.v1.Conc", conc, nil), &impl{})
	s1.RegisterService(pb.Desc("app.v1.Idle", []string{"M"}, []string{"S"}), &impl{})
	c1, c2 := dial1(), dial2()

	gate, dialGate := start("gate", grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
		return nil, status.Error(codes.PermissionDenied, "no")
	}))
	gate.RegisterService(pb.Desc("app.v1.Gate", []string{"Denied"}, nil), &impl{})
	cg := dialGate()

	unknown, dialUnknown := start("unknown", grpc.UnknownServiceHandler(func(srv any, ss grpc.ServerStream) error { return nil }))
	unknown.RegisterService(pb.Desc("app.v1.Known", []string{"M"}, nil), &impl{})
	cu := dialUnknown()

	httpS := grpc.NewServer()
	httpS.RegisterService(pb.Desc("app.v1.Http", []string{"M"}, nil), &impl{})
	std := http.NewServeMux()
	std.Handle("/app.v1.Http/", httpS)

	times(2, func() error { return call(c1, "/app.v1.Svc/Get") })
	times(1, func() error { return call(c2, "/app.v1.Svc/Get") })
	times(4, func() error { return stream(c1, "/app.v1.Svc/List") })
	times(5, func() error { return stream(c2, "/app.v1.Svc/Upload") })
	times(6, func() error { return stream(c1, "/app.v1.Svc/Chat") })
	times(2, func() error { return call(c1, "/app.v1.Alias/Get") })
	times(1, func() error { return stream(c1, "/app.v1.Alias/Chat") })
	hc := grpc_health_v1.NewHealthClient(c1)
	for range 2 {
		if _, err := hc.Check(context.Background(), &grpc_health_v1.HealthCheckRequest{}); err != nil {
			fmt.Println("error", err)
		}
	}
	times(2, func() error { return call(c1, "/app.v1.Bare/M") })
	times(1, func() error { return call(c1, "/app.v1.St*r/M") })
	times(1, func() error { return call(c1, "/app.v1.{id}/M") })
	for range 2 {
		if err := call(cg, "/app.v1.Gate/Denied"); status.Code(err) != codes.PermissionDenied {
			fmt.Println("error", err)
		}
	}
	times(1, func() error { return call(cu, "/app.v1.Known/M") })
	for _, m := range []string{"/app.v1.Nope/X", "/app.v1.Known/Nope", "nomethod"} {
		_ = stream(cu, m)
	}
	for range 3 {
		req := httptest.NewRequest(http.MethodPost, "/app.v1.Http/M", strings.NewReader("\x00\x00\x00\x00\x01x"))
		req.ProtoMajor, req.ProtoMinor, req.Proto = 2, 0, "HTTP/2.0"
		req.Header.Set("Content-Type", "application/grpc+app-raw")
		std.ServeHTTP(httptest.NewRecorder(), req)
	}
	var wg sync.WaitGroup
	begin := make(chan struct{})
	for k := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-begin
			for range k + 1 {
				if err := call(c1, fmt.Sprintf("/app.v1.Conc/K%d", k)); err != nil {
					fmt.Println("error", err)
				}
			}
		}()
	}
	close(begin)
	wg.Wait()
	fmt.Println("slots", otherlodeHits[0], otherlodeHits[1])
	fmt.Println("ready")
	select {}
}
