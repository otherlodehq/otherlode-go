package u

type Ph2[X interface{ Run() }] struct{ n int }

func (Ph2[X]) Do() {
	var x X
	x.Run()
}
