package hard

func Before() int { return 1 }

//line other.go:40
func Lined() int { return Before() + 1 }
