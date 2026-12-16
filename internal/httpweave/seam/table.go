package seam

import (
	"strings"
	"sync"
)

const (
	otherlodeMaxAnswers = 8
	otherlodeMaxNames   = 256
)

type otherlodeTable struct {
	mu     sync.Mutex
	slots  map[string]int32
	bySlot map[int32][]int
	recs   []otherlodeRecord
	state  int
	detail string
}

func (t *otherlodeTable) add(r otherlodeRecord) int32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.assignLocked(r.verb+" "+r.route, 1)
	if s != 0 {
		t.publishLocked(s, r)
	}
	return s
}

func (t *otherlodeTable) assign(key string, first int) int32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.assignLocked(key, first)
}

func (t *otherlodeTable) publish(s int32, r otherlodeRecord) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s != 0 {
		t.publishLocked(s, r)
	}
}

func (t *otherlodeTable) assignLocked(key string, first int) int32 {
	if t.state != 0 {
		return 0
	}
	if t.slots == nil {
		t.slots = map[string]int32{}
		t.bySlot = map[int32][]int{}
	}
	s, ok := t.slots[key]
	if !ok {
		if len(t.slots)+first >= otherlodeSlots {
			t.state, t.detail = 1, key
			return 0
		}
		s = int32(len(t.slots) + first)
		t.slots[key] = s
	}
	return s
}

func (t *otherlodeTable) publishLocked(s int32, r otherlodeRecord) {
	if t.state != 0 {
		return
	}
	r.slot = int(s)
	held := t.bySlot[s]
	group := otherlodeGroup(r)
	groups := map[string]bool{}
	same := 0
	for _, i := range held {
		o := t.recs[i]
		if o.handlerKind == -1 || (o.handlerKind == r.handlerKind && o.handler == r.handler && o.handlerFile == r.handlerFile &&
			o.registrant == r.registrant && o.registrantFile == r.registrantFile) {
			return
		}
		g := otherlodeGroup(o)
		groups[g] = true
		if g == group {
			same++
		}
	}
	if (same == 0 && len(groups) == otherlodeMaxAnswers) || same == otherlodeMaxNames {
		r = otherlodeRecord{slot: int(s), verb: r.verb, route: r.route, pattern: r.pattern, handlerKind: -1}
	}
	t.bySlot[s] = append(held, len(t.recs))
	t.recs = append(t.recs, r)
}

func (t *otherlodeTable) fail(detail string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state == 0 {
		t.state, t.detail = 3, detail
	}
}

func (t *otherlodeTable) read(from int) ([]otherlodeRecord, int, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if from > len(t.recs) {
		from = len(t.recs)
	}
	return append([]otherlodeRecord(nil), t.recs[from:]...), t.state, t.detail
}

func otherlodeIdentity(pattern string) (verb, route string) {
	verb = "*"
	rest := pattern
	if i := strings.IndexAny(rest, " \t"); i >= 0 && !strings.Contains(rest[:i], "/") {
		verb = rest[:i]
		rest = strings.TrimLeft(rest[i+1:], " \t")
	}
	i := strings.IndexByte(rest, '/')
	if i < 0 {
		return verb, "/"
	}
	segs := strings.Split(rest[i+1:], "/")
	out := make([]string, 0, len(segs)+1)
	for k, s := range segs {
		last := k == len(segs)-1
		wild := len(s) >= 2 && s[0] == '{' && s[len(s)-1] == '}' && !strings.HasPrefix(s, "{{")
		switch {
		case s == "" && last:
			out = append(out, "*")
		case s == "":
		case wild && s == "{$}" && last:
		case wild && strings.HasSuffix(s, "...}") && last:
			out = append(out, "*")
		default:
			out = append(out, s)
		}
	}
	return verb, "/" + strings.Join(out, "/")
}

func otherlodePackageOf(fn string) string {
	s := fn
	if i := strings.IndexByte(s, '['); i >= 0 {
		s = s[:i]
	}
	i := strings.LastIndexByte(s, '/')
	j := strings.IndexByte(s[i+1:], '.')
	if j < 0 {
		return ""
	}
	return fn[:i+1+j]
}

func otherlodeGroup(r otherlodeRecord) string {
	handler := r.handler
	if r.handlerKind == 1 {
		handler = otherlodePackageOf(r.handler)
	}
	dir := ""
	if i := strings.LastIndexByte(r.registrantFile, '/'); i >= 0 {
		dir = r.registrantFile[:i]
	}
	return string(rune('0'+r.handlerKind)) + "\x00" + r.handlerFile + "\x00" + handler + "\x00" + otherlodePackageOf(r.registrant) + "\x00" + dir
}
