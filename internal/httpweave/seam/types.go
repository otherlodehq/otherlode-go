package seam

const otherlodeSlots = 8192

type otherlodeRecord struct {
	slot           int
	verb           string
	route          string
	pattern        string
	handlerKind    int
	handler        string
	handlerFile    string
	registrant     string
	registrantFile string
}

type otherlodeSeam struct {
	version int
	reason  string
	size    int
	hits    *[otherlodeSlots]uint64
	read    func(from int) ([]otherlodeRecord, int, string)
}
