package seam

const (
	otherlodeMaxAnswers = 256
	otherlodeFirstSlot  = 2
)

type otherlodeTable struct {
	slots  map[string]int32
	bySlot map[int32][]int
	recs   []otherlodeRecord
	state  int
	detail string
}

func (t *otherlodeTable) add(r otherlodeRecord) int32 {
	otherlodeTake()
	defer otherlodeRelease()
	s := t.assignLocked(r.verb, r.route)
	t.publishLocked(s, r)
	return s
}

func (t *otherlodeTable) assign(verb, route string) int32 {
	otherlodeTake()
	defer otherlodeRelease()
	return t.assignLocked(verb, route)
}

func (t *otherlodeTable) publish(s int32, r otherlodeRecord) {
	otherlodeTake()
	defer otherlodeRelease()
	t.publishLocked(s, r)
}

func (t *otherlodeTable) fail(detail string) {
	otherlodeTake()
	defer otherlodeRelease()
	t.failLocked(detail)
}

func (t *otherlodeTable) refuse(detail string) { t.refuseAs(5, detail) }

func (t *otherlodeTable) refuseAs(state int, detail string) {
	otherlodeTake()
	defer otherlodeRelease()
	t.refuseLocked(state, detail)
}

func (t *otherlodeTable) failLocked(detail string) {
	if t.state == 0 {
		t.state, t.detail = 3, detail
	}
}

func (t *otherlodeTable) refuseLocked(state int, detail string) {
	if t.state == 0 {
		t.state, t.detail = state, detail
	}
}

func (t *otherlodeTable) read(from int) ([]otherlodeRecord, int, string) {
	otherlodeTake()
	defer otherlodeRelease()
	if from > len(t.recs) {
		from = len(t.recs)
	}
	return append([]otherlodeRecord(nil), t.recs[from:]...), t.state, t.detail
}

func (t *otherlodeTable) assignLocked(verb, route string) int32 {
	if t.state != 0 {
		return 0
	}
	if t.slots == nil {
		t.slots = map[string]int32{}
		t.bySlot = map[int32][]int{}
	}
	key := verb + " " + route
	s, ok := t.slots[key]
	if !ok {
		if len(t.slots)+otherlodeFirstSlot >= otherlodeSlots {
			t.state, t.detail = 1, key
			return 0
		}
		s = int32(len(t.slots) + otherlodeFirstSlot)
		t.slots[key] = s
	}
	return s
}

func (t *otherlodeTable) publishLocked(s int32, r otherlodeRecord) {
	if s < otherlodeFirstSlot || t.state != 0 {
		return
	}
	r.slot = int(s)
	held := t.bySlot[s]
	for _, i := range held {
		o := t.recs[i]
		if o.capped || (o.pc == r.pc && o.typ == r.typ) {
			return
		}
	}
	if len(held) == otherlodeMaxAnswers {
		r = otherlodeRecord{slot: int(s), verb: r.verb, route: r.route, pattern: r.pattern, capped: true}
	}
	t.bySlot[s] = append(held, len(t.recs))
	t.recs = append(t.recs, r)
}
