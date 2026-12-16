package seam

func otherlodeGinRoute(path string, escaped bool) string {
	out := make([]byte, 0, len(path)+2)
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch {
		case escaped && c == '\\' && i+1 < len(path) && path[i+1] == ':':
			out = append(out, ':')
			i++
		case c == ':':
			j := i + 1
			for j < len(path) && path[j] != '/' {
				j++
			}
			out = append(out, '{')
			out = append(out, path[i+1:j]...)
			out = append(out, '}')
			i = j - 1
		case c == '*':
			out = append(out, '*')
			for i+1 < len(path) && path[i+1] != '/' {
				i++
			}
		default:
			out = append(out, c)
		}
	}
	if len(out) > 1 && out[len(out)-1] == '/' {
		out = out[:len(out)-1]
	}
	return string(out)
}
