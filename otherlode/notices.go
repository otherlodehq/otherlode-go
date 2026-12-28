package otherlode

import (
	"strings"
	"sync"
	"time"
)

const maxNotices = 32

var noticeText = map[string]string{
	"service-over-cap": "Otherlode stores this service's payloads but does not track the service, because your plan tracks no more services. " +
		"See https://otherlode.dev/docs/server/scope#your-plan-tracks-a-fixed-number-of-services",
	"environment-not-tracked": "Otherlode stores this environment's payloads but does not track the environment, because the service already has as many environments as Otherlode tracks. " +
		"See https://otherlode.dev/docs/server/scope#a-service-watches-at-most-10-environments",
}

type notices struct {
	mu   sync.Mutex
	last map[string]time.Time
	now  func() time.Time
}

func newNotices() *notices {
	return &notices{last: map[string]time.Time{}, now: time.Now}
}

func (n *notices) report(headers []string, warn func(string)) {
	for _, h := range headers {
		for _, v := range strings.Split(h, ",") {
			v = n.shown(printable(strings.TrimSpace(v)))
			if v == "" || !n.due(v) {
				continue
			}
			if text, ok := noticeText[v]; ok {
				warn(text)
			} else {
				warn("notice from the receiver: " + v)
			}
		}
	}
}

func (n *notices) shown(v string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	_, known := noticeText[v]
	_, seen := n.last[v]
	if v == "" || known || seen || len(n.last) < maxNotices {
		return v
	}
	return "unknown"
}

func (n *notices) due(v string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	last, seen := n.last[v]
	now := n.now()
	if seen && now.Sub(last) < time.Hour {
		return false
	}
	n.last[v] = now
	return true
}
