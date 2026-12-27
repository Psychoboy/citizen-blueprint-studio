// Package dcbtest builds small made-up game databases for tests.
package dcbtest

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"

	"citizen-blueprint-studio/internal/dcb"
)

// Object is a struct instance: its type and the fields that are not empty. Fields hold
// string, bool, int, float64, Ref, Object, []string or []Object.
type Object struct {
	Type   string
	Fields map[string]any
}

// Ref is the ID of another record.
type Ref string

type Record struct {
	Name, File, ID string
	Object
}

type Field struct {
	Name   string
	Kind   dcb.Kind
	Array  bool
	Struct string
}

type Struct struct {
	Name, Parent string
	Fields       []Field
}

type builder struct {
	structs []Struct
	index   map[string]int
	data    [][][]byte
	values  map[dcb.Kind][]byte
	text    bytes.Buffer
	names   bytes.Buffer
}

var le = binary.LittleEndian

func add(b *bytes.Buffer, s string) uint32 {
	at := b.Len()
	b.WriteString(s + "\x00")
	return uint32(at)
}

func id(s string) []byte {
	raw, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(raw) != 16 {
		panic("bad ID " + s)
	}
	slices.Reverse(raw[:8])
	slices.Reverse(raw[8:])
	return raw
}

func (b *builder) fields(s int) []Field {
	d := b.structs[s]
	if d.Parent == "" {
		return d.Fields
	}
	return append(slices.Clone(b.fields(b.index[d.Parent])), d.Fields...)
}

func (b *builder) add(objects ...Object) (s, first int) {
	s = b.find(objects[0].Type)
	first = len(b.data[s])
	b.data[s] = append(b.data[s], make([][]byte, len(objects))...)
	for i, o := range objects {
		raw := b.encode(s, o)
		b.data[s][first+i] = raw
	}
	return s, first
}

func (b *builder) find(name string) int {
	i, ok := b.index[name]
	if !ok {
		panic("no struct " + name)
	}
	return i
}

func pointer(s, i int) []byte {
	return le.AppendUint32(le.AppendUint32(nil, uint32(s)), uint32(i))
}

func (b *builder) encode(s int, o Object) []byte {
	var out []byte
	for name := range o.Fields {
		if !slices.ContainsFunc(b.fields(s), func(f Field) bool { return f.Name == name }) {
			panic(fmt.Sprintf("%s has no field %s", o.Type, name))
		}
	}
	for _, f := range b.fields(s) {
		v := o.Fields[f.Name]
		if !f.Array {
			out = append(out, b.value(f, v)...)
			continue
		}
		count, first := 0, 0
		switch list := v.(type) {
		case []string:
			count, first = len(list), len(b.values[f.Kind])/4
			for _, x := range list {
				b.values[f.Kind] = le.AppendUint32(b.values[f.Kind], add(&b.text, x))
			}
		case []Object:
			count = len(list)
			if f.Kind == dcb.Inline && count > 0 {
				_, first = b.add(list...)
			} else if count > 0 {
				var ptrs []byte
				for _, x := range list {
					ptrs = append(ptrs, pointer(b.add(x))...)
				}
				first = len(b.values[f.Kind]) / 8
				b.values[f.Kind] = append(b.values[f.Kind], ptrs...)
			}
		}
		out = append(out, pointer(count, first)...)
	}
	return out
}

func (b *builder) value(f Field, v any) []byte {
	switch f.Kind {
	case dcb.Bool:
		if v == true {
			return []byte{1}
		}
		return []byte{0}
	case dcb.Int32:
		n, _ := v.(int)
		return le.AppendUint32(nil, uint32(int32(n)))
	case dcb.Float:
		n, _ := v.(float64)
		return le.AppendUint32(nil, math.Float32bits(float32(n)))
	case dcb.String, dcb.Locale, dcb.Enum:
		s, _ := v.(string)
		return le.AppendUint32(nil, add(&b.text, s))
	case dcb.Reference:
		if r, ok := v.(Ref); ok {
			return append(make([]byte, 4), id(string(r))...)
		}
		return make([]byte, 20)
	case dcb.Inline:
		o, _ := v.(Object)
		return b.encode(b.find(f.Struct), o)
	case dcb.Strong:
		if o, ok := v.(Object); ok {
			return pointer(b.add(o))
		}
		return pointer(math.MaxUint32, math.MaxUint32)
	}
	panic("unsupported field")
}

// Build writes a database with this layout and these records.
func Build(structs []Struct, records []Record) []byte {
	b := &builder{structs: structs, index: map[string]int{}, data: make([][][]byte, len(structs)), values: map[dcb.Kind][]byte{}}
	for i, s := range structs {
		b.index[s.Name] = i
	}
	var defs, props, recs, maps, instances []byte
	total := 0
	for _, s := range structs {
		parent := uint32(math.MaxUint32)
		if s.Parent != "" {
			parent = uint32(b.find(s.Parent))
		}
		defs = le.AppendUint32(le.AppendUint32(defs, add(&b.names, s.Name)), parent)
		defs = le.AppendUint16(le.AppendUint16(defs, uint16(len(s.Fields))), uint16(total))
		defs = le.AppendUint32(defs, 0)
		total += len(s.Fields)
		for _, f := range s.Fields {
			target, array := 0, uint16(0)
			if f.Struct != "" {
				target = b.find(f.Struct)
			}
			if f.Array {
				array = 1
			}
			props = le.AppendUint32(props, add(&b.names, f.Name))
			for _, v := range []uint16{uint16(target), uint16(f.Kind), array, 0} {
				props = le.AppendUint16(props, v)
			}
		}
	}
	for _, r := range records {
		s, i := b.add(r.Object)
		recs = le.AppendUint32(le.AppendUint32(recs, add(&b.names, r.Name)), add(&b.text, r.File))
		recs = le.AppendUint32(le.AppendUint32(recs, 0), uint32(s))
		recs = append(recs, id(r.ID)...)
		recs = le.AppendUint16(le.AppendUint16(recs, uint16(i)), 0)
	}
	for i := range structs {
		maps = le.AppendUint32(le.AppendUint32(maps, uint32(len(b.data[i]))), uint32(i))
		instances = append(instances, bytes.Join(b.data[i], nil)...)
	}
	counts := make([]int, 26)
	counts[0], counts[1], counts[3], counts[4] = len(structs), total, len(structs), len(records)
	counts[17], counts[18] = len(b.values[dcb.String])/4, len(b.values[dcb.Locale])/4
	counts[20] = len(b.values[dcb.Strong]) / 8
	counts[24], counts[25] = b.text.Len(), b.names.Len()
	out := make([]byte, 16)
	for _, n := range counts {
		out = le.AppendUint32(out, uint32(n))
	}
	return slices.Concat(out, defs, props, maps, recs, b.values[dcb.String], b.values[dcb.Locale], b.values[dcb.Strong], b.text.Bytes(), b.names.Bytes(), instances)
}
