module example.com/demo

go 1.26

require (
	example.com/ledger v0.0.0
	example.com/textfmt v0.0.0
	example.com/wire v0.0.0
	go.otherlode.dev/go v0.0.0
)

require example.com/units v0.0.0 // indirect

replace go.otherlode.dev/go => ../

replace (
	example.com/ledger => ./deps/ledger
	example.com/textfmt => ./deps/textfmt
	example.com/units => ./deps/units
	example.com/wire => ./deps/wire
)
