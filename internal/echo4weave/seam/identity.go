package seam

func otherlodeEchoRoute(path string, inlineVerb bool) string {
	if path == "" {
		path = "/"
	} else if path[0] != '/' {
		path = "/" + path
	}
	out := make([]byte, 0, len(path)+2)
	for i := 0; i < len(path); {
		switch {
		case path[i] == '\\' && i+1 < len(path) && path[i+1] == ':':
			out = append(out, ':')
			i += 2
		case path[i] == ':':
			start := i + 1
			j := start
			plain := true
			for j < len(path) && path[j] != '/' {
				if path[j] == '\\' && j+1 < len(path) && path[j+1] == ':' {
					if inlineVerb && plain && otherlodeIsInlineVerb(path[j+2:]) {
						break
					}
					for j < len(path) && path[j] != '/' {
						j++
					}
					break
				}
				if path[j] == ':' || path[j] == '*' {
					plain = false
				}
				j++
			}
			out = append(out, '{')
			out = append(out, path[start:j]...)
			out = append(out, '}')
			i = j
		case path[i] == '*':
			out = append(out, '*')
			for i < len(path) && path[i] != '/' {
				i++
			}
		default:
			out = append(out, path[i])
			i++
		}
	}
	if len(out) > 1 && out[len(out)-1] == '/' {
		out = out[:len(out)-1]
	}
	return string(out)
}

func otherlodeIsInlineVerb(rest string) bool {
	for i := 0; i < len(rest) && rest[i] != '/'; i++ {
		switch rest[i] {
		case '*':
			return false
		case ':':
			if i == 0 || rest[i-1] != '\\' {
				return false
			}
		}
	}
	return true
}
