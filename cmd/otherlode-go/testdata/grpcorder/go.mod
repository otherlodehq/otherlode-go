module example.com/grpcorder

go 1.26

require (
	a.example/one v0.0.0
	b.example/two v0.0.0
	github.com/aaa/pre v0.0.0
	google.golang.org/grpc v1.86.0
	google.golang.org/grpcz v0.0.0
	github.com/zzz/post v0.0.0
	go.a/x v0.0.0
	go.otherlode.dev/go v0.0.0
	go.z/x v0.0.0
)

replace a.example/one => ./mods/one

replace b.example/two => ./mods/two

replace github.com/aaa/pre => ./mods/pre

replace google.golang.org/grpcz => ./mods/grpcz

replace github.com/zzz/post => ./mods/post

replace go.a/x => ./mods/gox

replace go.z/x => ./mods/goz

require (
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.42.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)
