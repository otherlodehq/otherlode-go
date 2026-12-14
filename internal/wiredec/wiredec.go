// Package wiredec decodes the runtime's payloads with the standard library.
// It reads every field the wire schema declares and refuses any other.
package wiredec

import (
	"encoding/binary"
	"fmt"
)

// Kind is how a schema field reads on the wire.
type Kind uint8

const (
	// KindVarint covers bools, enums and integers.
	KindVarint Kind = iota + 1
	KindString
	KindMessage
)

// Field describes one field of a message.
type Field struct {
	Name     string
	Kind     Kind
	Message  string
	Repeated bool
}

func varint(name string) Field       { return Field{Name: name, Kind: KindVarint} }
func str(name string) Field          { return Field{Name: name, Kind: KindString} }
func strs(name string) Field         { return Field{Name: name, Kind: KindString, Repeated: true} }
func msg(name, message string) Field { return Field{Name: name, Kind: KindMessage, Message: message} }
func msgs(name, message string) Field {
	return Field{Name: name, Kind: KindMessage, Message: message, Repeated: true}
}

// Schemas returns the field table of every message. The caller must not
// change it.
func Schemas() map[string]map[int]Field { return schemas }

// Error reports a payload the decoder cannot read in full.
type Error struct {
	Message string
	Field   int
	Reason  string
}

func (e *Error) Error() string {
	if e.Field == 0 {
		return fmt.Sprintf("%s: %s", e.Message, e.Reason)
	}
	return fmt.Sprintf("%s field %d: %s", e.Message, e.Field, e.Reason)
}

// Value is one decoded field value.
type Value struct {
	U uint64
	S string
	M *Message
}

// Message is a decoded message. Absent fields read as their zero value.
type Message struct {
	Name string
	vals map[int][]Value
}

// DecodeManifest decodes a ProbeManifest.
func DecodeManifest(b []byte) (*Message, error) { return decode("ProbeManifest", b) }

// DecodeDeltaBatch decodes a DeltaBatch.
func DecodeDeltaBatch(b []byte) (*Message, error) { return decode("DeltaBatch", b) }

func decode(name string, b []byte) (*Message, error) {
	table := schemas[name]
	m := &Message{Name: name, vals: map[int][]Value{}}
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, &Error{Message: name, Reason: "the field key is damaged"}
		}
		b = b[n:]
		num, wire := int(key>>3), int(key&7)
		f, ok := table[num]
		if !ok {
			return nil, &Error{Message: name, Field: num, Reason: "the field is not in the schema this decoder reads"}
		}
		switch {
		case wire == 0 && f.Kind == KindVarint:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return nil, &Error{Message: name, Field: num, Reason: "the varint is damaged"}
			}
			b = b[n:]
			m.vals[num] = append(m.vals[num], Value{U: v})
		case wire == 2 && f.Kind != KindVarint:
			l, n := binary.Uvarint(b)
			if n <= 0 || l > uint64(len(b)-n) {
				return nil, &Error{Message: name, Field: num, Reason: "the length is damaged"}
			}
			body := b[n : n+int(l)]
			b = b[n+int(l):]
			if f.Kind == KindString {
				m.vals[num] = append(m.vals[num], Value{S: string(body)})
				continue
			}
			sub, err := decode(f.Message, body)
			if err != nil {
				return nil, err
			}
			m.vals[num] = append(m.vals[num], Value{M: sub})
		default:
			return nil, &Error{Message: name, Field: num, Reason: fmt.Sprintf("wire type %d does not match the schema", wire)}
		}
	}
	return m, nil
}

// Values returns every value the field holds, in wire order.
func (m *Message) Values(num int) []Value { return m.vals[num] }

// Has reports whether the field is on the wire.
func (m *Message) Has(num int) bool { return len(m.vals[num]) > 0 }

func (m *Message) last(num int) Value {
	if v := m.vals[num]; len(v) > 0 {
		return v[len(v)-1]
	}
	return Value{}
}

// Uint returns the field's last varint, or 0.
func (m *Message) Uint(num int) uint64 { return m.last(num).U }

// Int returns the field's last varint as a signed value, or 0.
func (m *Message) Int(num int) int64 { return int64(m.last(num).U) }

// Bool returns the field's last varint as a bool.
func (m *Message) Bool(num int) bool { return m.last(num).U != 0 }

// Str returns the field's last string, or "".
func (m *Message) Str(num int) string { return m.last(num).S }

// Strs returns every string the repeated field holds.
func (m *Message) Strs(num int) []string {
	var out []string
	for _, v := range m.vals[num] {
		out = append(out, v.S)
	}
	return out
}

// Msg returns the field's last message, or nil.
func (m *Message) Msg(num int) *Message { return m.last(num).M }

// Msgs returns every message the repeated field holds.
func (m *Message) Msgs(num int) []*Message {
	var out []*Message
	for _, v := range m.vals[num] {
		out = append(out, v.M)
	}
	return out
}
