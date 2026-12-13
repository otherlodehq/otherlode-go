module example.com/deps

go 1.26

require (
	example.org/dep v0.0.0
	example.org/drv v0.0.0
	example.org/lazy v0.0.0
	go.otherlode.dev/go v0.0.0
)

replace example.org/dep => ./dep

replace example.org/lazy => ./lazy

replace example.org/drv => ./drv
