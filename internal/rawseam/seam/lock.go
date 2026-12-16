package seam

import "sync"

var otherlodeMu sync.Mutex

func otherlodeTake()    { otherlodeMu.Lock() }
func otherlodeRelease() { otherlodeMu.Unlock() }
