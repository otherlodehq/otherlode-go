package gensrc

type Src[E any] interface{ Next() E }

type Pair[K, V any] interface{ Put(k K, v V) bool }

type Namer interface{ Name9() string }
