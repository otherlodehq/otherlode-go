package wiretest

import (
	"fmt"
	"testing"

	pb "buf.build/gen/go/otherlode/otherlode/protocolbuffers/go/otherlode/v1"
	"go.otherlode.dev/go/internal/wiredec"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func descriptors(roots ...protoreflect.MessageDescriptor) map[string]protoreflect.MessageDescriptor {
	out := map[string]protoreflect.MessageDescriptor{}
	var walk func(md protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		if _, ok := out[string(md.Name())]; ok {
			return
		}
		out[string(md.Name())] = md
		for i := 0; i < md.Fields().Len(); i++ {
			if m := md.Fields().Get(i).Message(); m != nil {
				walk(m)
			}
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

func payloadRoots() map[string]protoreflect.MessageDescriptor {
	return descriptors((&pb.ProbeManifest{}).ProtoReflect().Descriptor(), (&pb.DeltaBatch{}).ProtoReflect().Descriptor())
}

func wantField(fd protoreflect.FieldDescriptor) wiredec.Field {
	f := wiredec.Field{Name: string(fd.Name()), Repeated: fd.IsList()}
	switch fd.Kind() {
	case protoreflect.MessageKind:
		f.Kind, f.Message = wiredec.KindMessage, string(fd.Message().Name())
	case protoreflect.StringKind:
		f.Kind = wiredec.KindString
	case protoreflect.BoolKind, protoreflect.EnumKind, protoreflect.Int32Kind, protoreflect.Int64Kind, protoreflect.Uint32Kind, protoreflect.Uint64Kind:
		f.Kind = wiredec.KindVarint
	}
	return f
}

func TestDecoderSchemaMatchesTheBindings(t *testing.T) {
	want := payloadRoots()
	got := wiredec.Schemas()
	for name, md := range want {
		table, ok := got[name]
		if !ok {
			t.Errorf("message %s is in the bindings and not in the decoder", name)
			continue
		}
		for i := 0; i < md.Fields().Len(); i++ {
			fd := md.Fields().Get(i)
			w := wantField(fd)
			if w.Kind == 0 {
				t.Errorf("%s.%s has kind %v, which the decoder does not read", name, fd.Name(), fd.Kind())
				continue
			}
			if g, ok := table[int(fd.Number())]; !ok || g != w {
				t.Errorf("%s field %d: bindings %+v, decoder %+v (present %v)", name, fd.Number(), w, g, ok)
			}
		}
		if len(table) != md.Fields().Len() {
			t.Errorf("%s: the decoder has %d fields, the bindings %d", name, len(table), md.Fields().Len())
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("message %s is in the decoder and not in the bindings", name)
		}
	}
}

func fill(m protoreflect.Message) {
	fs := m.Descriptor().Fields()
	for i := 0; i < fs.Len(); i++ {
		fd := fs.Get(i)
		n := int64(fd.Number()) + 100
		scalar := func() protoreflect.Value {
			switch fd.Kind() {
			case protoreflect.BoolKind:
				return protoreflect.ValueOfBool(true)
			case protoreflect.StringKind:
				return protoreflect.ValueOfString(fmt.Sprintf("s%d", n))
			case protoreflect.EnumKind:
				vs := fd.Enum().Values()
				return protoreflect.ValueOfEnum(vs.Get(vs.Len() - 1).Number())
			case protoreflect.Int32Kind:
				return protoreflect.ValueOfInt32(int32(n))
			case protoreflect.Int64Kind:
				return protoreflect.ValueOfInt64(n << 20)
			case protoreflect.Uint32Kind:
				return protoreflect.ValueOfUint32(uint32(n))
			}
			panic("kind " + fd.Kind().String())
		}
		switch {
		case fd.IsList():
			l := m.Mutable(fd).List()
			for j := 0; j < 2; j++ {
				if fd.Message() != nil {
					e := l.NewElement()
					fill(e.Message())
					l.Append(e)
				} else {
					l.Append(scalar())
				}
			}
		case fd.Message() != nil:
			fill(m.Mutable(fd).Message())
		default:
			m.Set(fd, scalar())
		}
	}
}

func compareDecoded(t *testing.T, path string, want protoreflect.Message, got *wiredec.Message) {
	t.Helper()
	fs := want.Descriptor().Fields()
	for i := 0; i < fs.Len(); i++ {
		fd := fs.Get(i)
		num := int(fd.Number())
		here := fmt.Sprintf("%s.%s", path, fd.Name())
		if !want.Has(fd) {
			if got.Has(num) && !fd.IsList() && fd.Message() == nil && wantZero(fd, got) {
				continue
			}
			if got.Has(num) {
				t.Errorf("%s: decoded a field the bindings left unset", here)
			}
			continue
		}
		switch {
		case fd.IsList():
			l := want.Get(fd).List()
			vals := got.Values(num)
			if len(vals) != l.Len() {
				t.Errorf("%s: %d values, want %d", here, len(vals), l.Len())
				continue
			}
			for j := 0; j < l.Len(); j++ {
				if fd.Message() != nil {
					compareDecoded(t, fmt.Sprintf("%s[%d]", here, j), l.Get(j).Message(), vals[j].M)
				} else if vals[j].S != l.Get(j).String() {
					t.Errorf("%s[%d]: %q, want %q", here, j, vals[j].S, l.Get(j).String())
				}
			}
		case fd.Message() != nil:
			if sub := got.Msg(num); sub == nil {
				t.Errorf("%s: message missing", here)
			} else {
				compareDecoded(t, here, want.Get(fd).Message(), sub)
			}
		default:
			if !got.Has(num) {
				t.Errorf("%s: not decoded", here)
				continue
			}
			v := want.Get(fd)
			switch fd.Kind() {
			case protoreflect.StringKind:
				if got.Str(num) != v.String() {
					t.Errorf("%s: %q, want %q", here, got.Str(num), v.String())
				}
			case protoreflect.BoolKind:
				if got.Bool(num) != v.Bool() {
					t.Errorf("%s: %v, want %v", here, got.Bool(num), v.Bool())
				}
			case protoreflect.EnumKind:
				if got.Int(num) != int64(v.Enum()) {
					t.Errorf("%s: %d, want %d", here, got.Int(num), v.Enum())
				}
			case protoreflect.Uint32Kind:
				if got.Uint(num) != v.Uint() {
					t.Errorf("%s: %d, want %d", here, got.Uint(num), v.Uint())
				}
			default:
				if got.Int(num) != v.Int() {
					t.Errorf("%s: %d, want %d", here, got.Int(num), v.Int())
				}
			}
		}
	}
}

func wantZero(fd protoreflect.FieldDescriptor, got *wiredec.Message) bool {
	if fd.Kind() == protoreflect.StringKind {
		return got.Str(int(fd.Number())) == ""
	}
	return got.Uint(int(fd.Number())) == 0
}

func TestDecoderReadsEveryFieldTheBindingsEncode(t *testing.T) {
	m, b := &pb.ProbeManifest{}, &pb.DeltaBatch{}
	fill(m.ProtoReflect())
	fill(b.ProtoReflect())
	mb, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	bb, err := proto.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	dm, err := wiredec.DecodeManifest(mb)
	if err != nil {
		t.Fatal(err)
	}
	compareDecoded(t, "manifest", m.ProtoReflect(), dm)
	db, err := wiredec.DecodeDeltaBatch(bb)
	if err != nil {
		t.Fatal(err)
	}
	compareDecoded(t, "batch", b.ProtoReflect(), db)
}

func TestDecoderReadsWhatTheRuntimeEncodes(t *testing.T) {
	for _, f := range []struct {
		name, include string
		batches       int
	}{{"basic", "example.com/basic", 2}, {"branches", "example.com/branches", 1}, {"endpoints", "example.com/endpoints", 1},
		{"endpointsfull", "example.com/endpointsfull", 2}, {"generated", "example.com/generated", 1}, {"deps", "example.com/deps", 1}} {
		t.Run(f.name, func(t *testing.T) {
			s := runFixture(t, f.name, f.include, f.batches).sink
			s.mu.Lock()
			defer s.mu.Unlock()
			manifests, batches := 0, 0
			for i, raw := range s.raws {
				switch raw.path {
				case "/v1/otherlode/manifest":
					want := &pb.ProbeManifest{}
					if err := proto.Unmarshal(raw.body, want); err != nil {
						t.Fatal(err)
					}
					got, err := wiredec.DecodeManifest(raw.body)
					if err != nil {
						t.Fatalf("payload %d: %v", i, err)
					}
					compareDecoded(t, fmt.Sprintf("manifest %d", i), want.ProtoReflect(), got)
					manifests++
				case "/v1/otherlode/deltas":
					want := &pb.DeltaBatch{}
					if err := proto.Unmarshal(raw.body, want); err != nil {
						t.Fatal(err)
					}
					got, err := wiredec.DecodeDeltaBatch(raw.body)
					if err != nil {
						t.Fatalf("payload %d: %v", i, err)
					}
					compareDecoded(t, fmt.Sprintf("batch %d", i), want.ProtoReflect(), got)
					batches++
				default:
					t.Errorf("payload %d on %s", i, raw.path)
				}
			}
			if manifests == 0 || batches == 0 {
				t.Errorf("%d manifests and %d batches compared", manifests, batches)
			}
		})
	}
}
