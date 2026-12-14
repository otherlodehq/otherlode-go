package otherlode

type endpointLocation struct {
	id                int32
	verb              string
	route             string
	verbatim          string
	framework         string
	handlerClass      *string
	handlerMethod     *string
	handlerDescriptor *string
	registrant        *string
}

type endpointDelta struct {
	id          int32
	firstSeenAt int64
	hitsTotal   int64
}

type disabledModule struct {
	module string
	reason string
	at     int64
	kind   uint64
}

type frameworkMarker struct {
	id      string
	classes []string
	seenAt  int64
}
