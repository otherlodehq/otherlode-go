module example.com/muxorder

go 1.26

require (
	a.example/one v0.0.0
	b.example/two v0.0.0
	github.com/aaa/pre v0.0.0
	github.com/gorilla/mux v1.8.1
	github.com/gorilla/zz v0.0.0
	github.com/zzz/post v0.0.0
	go.a/x v0.0.0
	go.otherlode.dev/go v0.0.0
	go.z/x v0.0.0
)

replace a.example/one => ./mods/one

replace b.example/two => ./mods/two

replace github.com/aaa/pre => ./mods/pre

replace github.com/gorilla/zz => ./mods/zz

replace github.com/zzz/post => ./mods/post

replace go.a/x => ./mods/gox

replace go.z/x => ./mods/goz
