package p4k

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// archive builds a small file with the same layout as Data.p4k: zip64 sizes and offsets, zstd data.
func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	var out, dir []byte
	for name, text := range files {
		packed := enc.EncodeAll([]byte(text), nil)
		offset := uint64(len(out))
		local := make([]byte, 30)
		copy(local, "PK\x03\x14")
		le.PutUint16(local[26:], uint16(len(name)))
		le.PutUint16(local[28:], 5)
		out = append(append(append(append(out, local...), name...), "extra"...), packed...)

		head := make([]byte, 46)
		copy(head, "PK\x01\x02")
		le.PutUint16(head[10:], methodZstd)
		le.PutUint32(head[16:], crc32.Checksum([]byte(text), castagnoli))
		le.PutUint32(head[20:], max32)
		le.PutUint32(head[24:], max32)
		le.PutUint16(head[28:], uint16(len(name)))
		le.PutUint16(head[30:], 34)
		le.PutUint32(head[42:], max32)
		extra := le.AppendUint16(nil, 0x5000)
		extra = append(le.AppendUint16(extra, 2), 1, 2)
		extra = le.AppendUint16(le.AppendUint16(extra, 1), 24)
		for _, v := range []uint64{uint64(len(text)), uint64(len(packed)), offset} {
			extra = le.AppendUint64(extra, v)
		}
		dir = append(append(append(dir, head...), name...), extra...)
	}
	dirStart := uint64(len(out))
	out = append(out, dir...)
	recStart := uint64(len(out))
	rec := make([]byte, 56)
	copy(rec, "PK\x06\x06")
	le.PutUint64(rec[40:], uint64(len(dir)))
	le.PutUint64(rec[48:], dirStart)
	loc := make([]byte, 20)
	copy(loc, "PK\x06\x07")
	le.PutUint64(loc[8:], recStart)
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	le.PutUint32(end[12:], max32)
	le.PutUint32(end[16:], max32)
	return append(append(append(out, rec...), loc...), end...)
}

func TestListAndRead(t *testing.T) {
	want := strings.Repeat("greeting=hello\r\n", 500)
	data := archive(t, map[string]string{`Data\a.xml`: "<a/>", `Data\global.ini`: want, `Data\b.xml`: "<b/>"})
	r := bytes.NewReader(data)
	found, err := List(r, int64(len(data)), func(n []byte) bool { return bytes.HasSuffix(n, []byte(".ini")) })
	if err != nil || len(found) != 1 {
		t.Fatalf("found %v, %v", found, err)
	}
	got, err := Read(r, found[0], 1<<20)
	if err != nil || string(got) != want {
		t.Fatalf("got %d bytes, %v", len(got), err)
	}
	if _, err := Read(r, found[0], 10); err == nil {
		t.Error("an entry over the limit was unpacked")
	}
	bad := found[0]
	bad.CRC++
	if _, err := Read(r, bad, 1<<20); err == nil {
		t.Error("a wrong checksum was accepted")
	}
}

func TestIncompleteArchive(t *testing.T) {
	data := archive(t, map[string]string{"a": "b"})
	for _, cut := range [][]byte{nil, data[:len(data)-22], data[40:]} {
		if _, err := List(bytes.NewReader(cut), int64(len(cut)), func([]byte) bool { return true }); !errors.Is(err, ErrFormat) {
			t.Errorf("%d bytes: got %v", len(cut), err)
		}
	}
}
