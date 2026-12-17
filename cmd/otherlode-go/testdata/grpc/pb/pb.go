package pb

import (
	"context"

	"google.golang.org/grpc"
)

type SvcServer interface{}

func Unary(srv any, ctx context.Context, dec func(any) error, ic grpc.UnaryServerInterceptor) (any, error) {
	var b []byte
	if err := dec(&b); err != nil {
		return nil, err
	}
	if ic == nil {
		return &b, nil
	}
	info := &grpc.UnaryServerInfo{Server: srv, FullMethod: "x"}
	return ic(ctx, &b, info, func(ctx context.Context, req any) (any, error) { return req, nil })
}

func Stream(srv any, ss grpc.ServerStream) error {
	for {
		var b []byte
		if err := ss.RecvMsg(&b); err != nil {
			return nil
		}
		if err := ss.SendMsg(&b); err != nil {
			return err
		}
	}
}

var Svc_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "app.v1.Svc",
	HandlerType: (*SvcServer)(nil),
	Methods: []grpc.MethodDesc{
		{MethodName: "Get", Handler: Unary},
		{MethodName: "Never", Handler: Unary},
	},
	Streams: []grpc.StreamDesc{
		{StreamName: "List", Handler: Stream, ServerStreams: true},
		{StreamName: "Upload", Handler: Stream, ClientStreams: true},
		{StreamName: "Chat", Handler: Stream, ServerStreams: true, ClientStreams: true},
	},
}

func RegisterSvcServer(s grpc.ServiceRegistrar, srv SvcServer) {
	s.RegisterService(&Svc_ServiceDesc, srv)
}

func Desc(name string, methods, streams []string) *grpc.ServiceDesc {
	d := &grpc.ServiceDesc{ServiceName: name, HandlerType: (*SvcServer)(nil)}
	for _, m := range methods {
		d.Methods = append(d.Methods, grpc.MethodDesc{MethodName: m, Handler: Unary})
	}
	for _, s := range streams {
		d.Streams = append(d.Streams, grpc.StreamDesc{StreamName: s, Handler: Stream, ServerStreams: true, ClientStreams: true})
	}
	return d
}
