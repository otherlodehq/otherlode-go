// Package pbtest reads protobuf wire data field by field, for tests.
package pbtest

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Msg holds each field's values in wire order.
type Msg map[int][]Value

// Value is one field value: U for varints, B for length-delimited data.
type Value struct {
	Wire int
	U    uint64
	B    []byte
}

// Parse reads one message. It accepts varint and length-delimited fields only.
func Parse(b []byte) (Msg, error) {
	m := Msg{}
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errors.New("bad key")
		}
		b = b[n:]
		field, wire := int(key>>3), int(key&7)
		switch wire {
		case 0:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return nil, errors.New("bad varint")
			}
			b = b[n:]
			m[field] = append(m[field], Value{Wire: 0, U: v})
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return nil, errors.New("bad length")
			}
			m[field] = append(m[field], Value{Wire: 2, B: b[n : n+int(l)]})
			b = b[n+int(l):]
		default:
			return nil, fmt.Errorf("field %d: wire type %d", field, wire)
		}
	}
	return m, nil
}

// MustParse is Parse that panics on an error.
func MustParse(b []byte) Msg {
	m, err := Parse(b)
	if err != nil {
		panic(err)
	}
	return m
}

// Has reports whether the field is present.
func (m Msg) Has(f int) bool { return len(m[f]) > 0 }

// Uint returns the field's last varint, or 0.
func (m Msg) Uint(f int) uint64 {
	if v := m[f]; len(v) > 0 {
		return v[len(v)-1].U
	}
	return 0
}

// Int returns the field's last varint as an int64.
func (m Msg) Int(f int) int64 { return int64(m.Uint(f)) }

// Str returns the field's last value as a string, or "".
func (m Msg) Str(f int) string {
	if v := m[f]; len(v) > 0 {
		return string(v[len(v)-1].B)
	}
	return ""
}

// Strs returns every value of a repeated string field.
func (m Msg) Strs(f int) []string {
	out := []string{}
	for _, v := range m[f] {
		out = append(out, string(v.B))
	}
	return out
}

// Msg returns the field's last value as a message.
func (m Msg) Msg(f int) Msg {
	if v := m[f]; len(v) > 0 {
		return MustParse(v[len(v)-1].B)
	}
	return Msg{}
}

// Msgs returns every value of a repeated message field.
func (m Msg) Msgs(f int) []Msg {
	var out []Msg
	for _, v := range m[f] {
		out = append(out, MustParse(v.B))
	}
	return out
}
