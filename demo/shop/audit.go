package shop

// Audit keeps a log of order lines.
type Audit struct {
	lines []string
}

// Record appends a line.
func (a *Audit) Record(line string) {
	a.lines = append(a.lines, line)
}

// Entries returns the recorded lines.
func (a *Audit) Entries() []string {
	return a.lines
}
