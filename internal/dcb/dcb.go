// Package dcb reads the game's record database, Game2.dcb. The file describes its own
// layout, so callers look fields up by name and nothing depends on their position.
package dcb

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
)

type Kind uint16

const (
	Bool      Kind = 0x1
	Int8      Kind = 0x2
	Int16     Kind = 0x3
	Int32     Kind = 0x4
	Int64     Kind = 0x5
	Uint8     Kind = 0x6
	Uint16    Kind = 0x7
	Uint32    Kind = 0x8
	Uint64    Kind = 0x9
	String    Kind = 0xA
	Float     Kind = 0xB
	Double    Kind = 0xC
	Locale    Kind = 0xD
	GUID      Kind = 0xE
	Enum      Kind = 0xF
	Inline    Kind = 0x10
	Strong    Kind = 0x110
	Weak      Kind = 0x210
	Reference Kind = 0x310
)

const (
	blockSize = 64 << 10
	maxBlocks = 128
	maxCount  = 1 << 24
	maxText   = 4 << 10
)

var ErrFormat = errors.New("the game database is damaged or in an unknown format")

var le = binary.LittleEndian

// sizes of a value inside a struct. Arrays always take 8 bytes: count and first index.
var sizes = map[Kind]int64{
	Bool: 1, Int8: 1, Int16: 2, Int32: 4, Int64: 8, Uint8: 1, Uint16: 2, Uint32: 4, Uint64: 8,
	String: 4, Float: 4, Double: 8, Locale: 4, GUID: 16, Enum: 4, Strong: 8, Weak: 8, Reference: 20,
}

// The value arrays, in file order, with the header slot that holds each count.
var arrays = []struct {
	kind Kind
	slot int
}{
	{Int8, 6}, {Int16, 7}, {Int32, 8}, {Int64, 9}, {Uint8, 10}, {Uint16, 11}, {Uint32, 12}, {Uint64, 13},
	{Bool, 5}, {Float, 14}, {Double, 15}, {GUID, 16}, {String, 17}, {Locale, 18}, {Enum, 19},
	{Strong, 20}, {Weak, 21}, {Reference, 22},
}

type Field struct {
	Name   string
	Kind   Kind
	Array  bool
	Struct int
	at     int64
}

type structDef struct {
	name   string
	parent uint32
	props  int
	first  int
	size   int64
	fields map[string]Field
}

type prop struct {
	name uint32
	Field
}

// Record is a named entry point into the database.
type Record struct {
	Name string
	ID   string
	Object
	file uint32
}

// Object is one instance of a struct. The zero Object has no fields.
type Object struct {
	db     *DB
	strct  int
	offset int64
}

type DB struct {
	r       io.ReaderAt
	structs []structDef
	props   []prop
	start   []int64
	count   []uint32
	values  map[Kind]int64
	text    int64
	names   []byte
	records []Record
	byID    map[string]int
	blocks  map[int64][]byte
	order   []int64
	err     error
}

func Open(r io.ReaderAt, size int64) (*DB, error) {
	db := &DB{r: r, values: map[Kind]int64{}, blocks: map[int64][]byte{}, byID: map[string]int{}}
	head := make([]byte, 120)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, ErrFormat
	}
	var n [26]int64
	for i := range n {
		n[i] = int64(le.Uint32(head[16+4*i:]))
		if i < 23 && n[i] > maxCount || n[i] > size {
			return nil, ErrFormat
		}
	}
	const structSize, propSize, enumSize, mapSize = 16, 12, 8, 8
	fixed := 120 + n[0]*structSize + n[1]*propSize + n[2]*enumSize + n[3]*mapSize
	var values int64
	for _, a := range arrays {
		values += n[a.slot] * sizes[a.kind]
	}
	values += n[23] * 4
	table := func(at, length int64) ([]byte, error) {
		if at < 0 || length < 0 || at+length > size {
			return nil, ErrFormat
		}
		b := make([]byte, length)
		_, err := r.ReadAt(b, at)
		if err != nil && err != io.EOF {
			return nil, err
		}
		return b, nil
	}
	defs, err := table(120, fixed-120)
	if err != nil {
		return nil, err
	}

	var fault error
	for _, recordSize := range []int64{36, 32} {
		textAt := fixed + n[4]*recordSize + values
		if fault = db.load(table, defs, n, fixed, recordSize, textAt, size); fault == nil {
			return db, nil
		}
	}
	return nil, fault
}

func (db *DB) load(table func(at, length int64) ([]byte, error), defs []byte, n [26]int64, fixed, recordSize, textAt, size int64) error {
	var err error
	if db.names, err = table(textAt+n[24], n[25]); err != nil {
		return err
	}
	db.text = textAt

	db.structs = make([]structDef, n[0])
	for i := range db.structs {
		b := defs[16*i:]
		db.structs[i] = structDef{name: db.name(le.Uint32(b)), parent: le.Uint32(b[4:]), props: int(le.Uint16(b[8:])), first: int(le.Uint16(b[10:])), size: -1}
		if db.structs[i].name == "" {
			return ErrFormat
		}
	}
	defs = defs[16*n[0]:]
	db.props = make([]prop, n[1])
	for i := range db.props {
		b := defs[12*i:]
		db.props[i] = prop{le.Uint32(b), Field{Kind: Kind(le.Uint16(b[6:])), Array: le.Uint16(b[8:]) != 0, Struct: int(le.Uint16(b[4:]))}}
	}
	defs = defs[12*n[1]+8*n[2]:]

	db.start, db.count = make([]int64, n[0]), make([]uint32, n[0])
	at := textAt + n[24] + n[25]
	for i := range n[3] {
		count, s := le.Uint32(defs[8*i:]), le.Uint32(defs[8*i+4:])
		if int64(s) >= n[0] {
			return ErrFormat
		}
		length, err := db.sizeOf(int(s), 0)
		if err != nil {
			return err
		}
		db.start[s], db.count[s] = at, count
		at += int64(count) * length
	}
	if at != size {
		return ErrFormat
	}

	raw, err := table(fixed, n[4]*recordSize)
	if err != nil {
		return err
	}
	db.records = make([]Record, 0, n[4])
	tail := recordSize - 24
	for i := range n[4] {
		b := raw[i*recordSize:]
		id := formatID(b[tail+4:])
		o, ok := db.instance(int(le.Uint32(b[tail:])), uint32(le.Uint16(b[tail+20:])))
		if !ok {
			continue
		}
		db.byID[id] = len(db.records)
		db.records = append(db.records, Record{Name: db.name(le.Uint32(b)), ID: id, Object: o, file: le.Uint32(b[4:])})
	}

	at = fixed + n[4]*recordSize
	for _, a := range arrays {
		db.values[a.kind] = at
		at += n[a.slot] * sizes[a.kind]
	}
	return nil
}

func (db *DB) name(at uint32) string {
	if int(at) >= len(db.names) {
		return ""
	}
	b := db.names[at:]
	if end := bytes.IndexByte(b, 0); end >= 0 {
		return string(b[:end])
	}
	return ""
}

func (db *DB) sizeOf(i, depth int) (int64, error) {
	if i >= len(db.structs) || depth > 64 {
		return 0, ErrFormat
	}
	if s := db.structs[i].size; s >= 0 {
		return s, nil
	}
	var total int64
	err := db.eachProp(i, 0, func(p prop) error {
		n, err := db.width(p, depth)
		total += n
		return err
	})
	if err != nil {
		return 0, err
	}
	db.structs[i].size = total
	return total, nil
}

func (db *DB) width(p prop, depth int) (int64, error) {
	if p.Array {
		return 8, nil
	}
	if p.Kind == Inline {
		return db.sizeOf(p.Struct, depth+1)
	}
	n, ok := sizes[p.Kind]
	if !ok {
		return 0, fmt.Errorf("%w (field type %#x)", ErrFormat, int(p.Kind))
	}
	return n, nil
}

// eachProp visits the fields of a struct in storage order, inherited ones first.
func (db *DB) eachProp(i, depth int, visit func(prop) error) error {
	if i >= len(db.structs) || depth > 64 {
		return ErrFormat
	}
	s := db.structs[i]
	if s.parent != math.MaxUint32 {
		if err := db.eachProp(int(s.parent), depth+1, visit); err != nil {
			return err
		}
	}
	if s.first+s.props > len(db.props) {
		return ErrFormat
	}
	for _, p := range db.props[s.first : s.first+s.props] {
		if err := visit(p); err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) fields(i int) map[string]Field {
	s := &db.structs[i]
	if s.fields != nil {
		return s.fields
	}
	s.fields = map[string]Field{}
	var at int64
	db.fail(db.eachProp(i, 0, func(p prop) error {
		f := p.Field
		f.Name, f.at = db.name(p.name), at
		s.fields[f.Name] = f
		n, err := db.width(p, 0)
		at += n
		return err
	}))
	return s.fields
}

func (db *DB) instance(s int, index uint32) (Object, bool) {
	if s < 0 || s >= len(db.structs) || index >= db.count[s] {
		return Object{}, false
	}
	return Object{db, s, db.start[s] + int64(index)*db.structs[s].size}, true
}

// Err is the first read failure. Check it once after reading.
func (db *DB) Err() error { return db.err }

func (db *DB) fail(err error) {
	if err != nil && db.err == nil {
		db.err = err
	}
}

func (db *DB) block(i int64) []byte {
	if b, ok := db.blocks[i]; ok {
		return b
	}
	var b []byte
	if len(db.order) >= maxBlocks {
		b = db.blocks[db.order[0]]
		delete(db.blocks, db.order[0])
		db.order = db.order[1:]
	}
	if cap(b) < blockSize {
		b = make([]byte, blockSize)
	}
	n, err := db.r.ReadAt(b[:blockSize], i*blockSize)
	if err != nil && err != io.EOF {
		db.fail(err)
	}
	db.blocks[i], db.order = b[:n], append(db.order, i)
	return b[:n]
}

func (db *DB) read(at int64, into []byte) bool {
	for len(into) > 0 {
		b, skip := db.block(at/blockSize), int(at%blockSize)
		if at < 0 || skip >= len(b) {
			db.fail(ErrFormat)
			return false
		}
		n := copy(into, b[skip:])
		into, at = into[n:], at+int64(n)
	}
	return true
}

func (db *DB) u32(at int64) uint32 {
	var b [4]byte
	db.read(at, b[:])
	return le.Uint32(b[:])
}

func (db *DB) str(offset uint32) string {
	var out []byte
	for at := db.text + int64(offset); len(out) < maxText; {
		b, skip := db.block(at/blockSize), int(at%blockSize)
		if skip >= len(b) {
			break
		}
		if end := bytes.IndexByte(b[skip:], 0); end >= 0 {
			return string(append(out, b[skip:skip+end]...))
		}
		out = append(out, b[skip:]...)
		at += int64(len(b) - skip)
	}
	return string(out)
}

func formatID(b []byte) string {
	var d [16]byte
	for i := range 8 {
		d[i], d[8+i] = b[7-i], b[15-i]
	}
	h := hex.EncodeToString(d[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Records visits every record of one type.
func (db *DB) Records(typ string, visit func(Record)) {
	for _, r := range db.records {
		if db.structs[r.strct].name == typ {
			visit(r)
		}
	}
}

func (db *DB) Record(id string) (Record, bool) {
	i, ok := db.byID[id]
	if !ok {
		return Record{}, false
	}
	return db.records[i], true
}

// File is the path of the source file the record was built from.
func (r Record) File() string { return r.db.str(r.file) }

// Missing lists the fields of a type that this database does not have.
func (db *DB) Missing(typ string, names ...string) []string {
	for i := range db.structs {
		if db.structs[i].name != typ {
			continue
		}
		var out []string
		for _, n := range names {
			if _, ok := db.fields(i)[n]; !ok {
				out = append(out, typ+"."+n)
			}
		}
		return out
	}
	return []string{typ}
}

func (o Object) OK() bool { return o.db != nil }

func (o Object) Type() string {
	if o.db == nil {
		return ""
	}
	return o.db.structs[o.strct].name
}

func (o Object) field(name string, kinds ...Kind) (Field, int64, bool) {
	if o.db == nil {
		return Field{}, 0, false
	}
	f, ok := o.db.fields(o.strct)[name]
	if !ok {
		return f, 0, false
	}
	for _, k := range kinds {
		if f.Kind == k {
			return f, o.offset + f.at, true
		}
	}
	return f, 0, false
}

// Text returns a string, localization key or enum value.
func (o Object) Text(name string) string {
	f, at, ok := o.field(name, String, Locale, Enum)
	if !ok || f.Array {
		return ""
	}
	return o.db.str(o.db.u32(at))
}

func (o Object) Texts(name string) []string {
	f, at, ok := o.field(name, String, Locale, Enum)
	if !ok || !f.Array {
		return nil
	}
	var out []string
	o.db.span(at, func(i int64) { out = append(out, o.db.str(o.db.u32(o.db.values[f.Kind]+4*i))) })
	return out
}

func (o Object) Bool(name string) bool {
	f, at, ok := o.field(name, Bool)
	var b [1]byte
	return ok && !f.Array && o.db.read(at, b[:]) && b[0] != 0
}

func (o Object) Number(name string) float64 {
	f, at, ok := o.field(name, Int8, Int16, Int32, Int64, Uint8, Uint16, Uint32, Uint64, Float, Double)
	var b [8]byte
	if !ok || f.Array || !o.db.read(at, b[:sizes[f.Kind]]) {
		return 0
	}
	v := le.Uint64(b[:])
	switch f.Kind {
	case Int8:
		return float64(int8(v))
	case Int16:
		return float64(int16(v))
	case Int32:
		return float64(int32(v))
	case Int64:
		return float64(int64(v))
	case Float:
		return float64(math.Float32frombits(uint32(v)))
	case Double:
		return math.Float64frombits(v)
	}
	return float64(v)
}

// Ref returns the ID of the record a field refers to, or "".
func (o Object) Ref(name string) string {
	f, at, ok := o.field(name, Reference)
	if !ok || f.Array {
		return ""
	}
	return o.db.ref(at)
}

func (db *DB) ref(at int64) string {
	var b [20]byte
	if !db.read(at, b[:]) || bytes.Equal(b[4:], make([]byte, 16)) {
		return ""
	}
	return formatID(b[4:])
}

// Object follows an inline struct or pointer.
func (o Object) Object(name string) Object {
	f, at, ok := o.field(name, Inline, Strong)
	if !ok || f.Array {
		return Object{}
	}
	if f.Kind == Inline {
		return Object{o.db, f.Struct, at}
	}
	return o.db.pointer(at)
}

func (db *DB) pointer(at int64) Object {
	s := db.u32(at)
	if s == math.MaxUint32 {
		return Object{}
	}
	out, _ := db.instance(int(s), db.u32(at+4)&0xFFFF)
	return out
}

func (o Object) Objects(name string) []Object {
	f, at, ok := o.field(name, Inline, Strong)
	if !ok || !f.Array {
		return nil
	}
	var out []Object
	o.db.span(at, func(i int64) {
		var x Object
		if f.Kind == Inline {
			x, _ = o.db.instance(f.Struct, uint32(i))
		} else {
			x = o.db.pointer(o.db.values[Strong] + 8*i)
		}
		if x.OK() {
			out = append(out, x)
		}
	})
	return out
}

func (db *DB) span(at int64, visit func(int64)) {
	count, first := int64(db.u32(at)), int64(db.u32(at+4))
	if count > maxCount {
		db.fail(ErrFormat)
		return
	}
	for i := range count {
		visit(first + i)
	}
}
