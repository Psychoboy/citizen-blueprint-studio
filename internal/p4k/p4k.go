// Package p4k reads single files out of Star Citizen's Data.p4k, a zip64 archive with zstd entries.
package p4k

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"

	"github.com/klauspost/compress/zstd"
)

const (
	methodStore   = 0
	methodDeflate = 8
	methodZstd    = 100

	max32 = 0xFFFFFFFF
)

// Unlike a normal zip, Data.p4k stores CRC-32C checksums.
var castagnoli = crc32.MakeTable(crc32.Castagnoli)

var ErrFormat = errors.New("the archive is damaged, incomplete or in an unknown format")

type Entry struct {
	Name   string `json:"name"`
	Method uint16 `json:"method"`
	CRC    uint32 `json:"crc"`
	Packed uint64 `json:"packed"`
	Size   uint64 `json:"size"`
	Offset uint64 `json:"offset"`
}

// List streams the file index and returns the entries match accepts.
// The name passed to match is only valid during the call.
func List(r io.ReaderAt, size int64, match func(name []byte) bool) ([]Entry, error) {
	start, length, err := directory(r, size)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(io.NewSectionReader(r, start, length), 1<<20)
	var (
		found []Entry
		head  [46]byte
		buf   []byte
	)
	for {
		if _, err := io.ReadFull(br, head[:]); err == io.EOF {
			return found, nil
		} else if err != nil {
			return nil, ErrFormat
		}
		if !bytes.Equal(head[:4], []byte("PK\x01\x02")) {
			return nil, ErrFormat
		}
		nameLen := int(binary.LittleEndian.Uint16(head[28:]))
		extraLen := int(binary.LittleEndian.Uint16(head[30:]))
		commentLen := int(binary.LittleEndian.Uint16(head[32:]))
		n := nameLen + extraLen + commentLen
		if cap(buf) < n {
			buf = make([]byte, n)
		}
		buf = buf[:n]
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, ErrFormat
		}
		if !match(buf[:nameLen]) {
			continue
		}
		e := Entry{
			Name:   string(buf[:nameLen]),
			Method: binary.LittleEndian.Uint16(head[10:]),
			CRC:    binary.LittleEndian.Uint32(head[16:]),
			Packed: uint64(binary.LittleEndian.Uint32(head[20:])),
			Size:   uint64(binary.LittleEndian.Uint32(head[24:])),
			Offset: uint64(binary.LittleEndian.Uint32(head[42:])),
		}
		if err := e.applyZip64(buf[nameLen : nameLen+extraLen]); err != nil {
			return nil, err
		}
		found = append(found, e)
	}
}

func (e *Entry) applyZip64(extra []byte) error {
	var wide []*uint64
	for _, v := range []*uint64{&e.Size, &e.Packed, &e.Offset} {
		if *v == max32 {
			wide = append(wide, v)
		}
	}
	if len(wide) == 0 {
		return nil
	}
	for len(extra) >= 4 {
		id, n := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if n > len(extra) {
			break
		}
		if id == 1 {
			if n < 8*len(wide) {
				break
			}
			for i, v := range wide {
				*v = binary.LittleEndian.Uint64(extra[8*i:])
			}
			return nil
		}
		extra = extra[n:]
	}
	return ErrFormat
}

func directory(r io.ReaderAt, size int64) (start, length int64, err error) {
	tail := make([]byte, min(size, 1<<16+256))
	if _, err := r.ReadAt(tail, size-int64(len(tail))); err != nil && err != io.EOF {
		return 0, 0, err
	}
	end := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if end < 0 || len(tail)-end < 22 {
		return 0, 0, ErrFormat
	}
	length = int64(binary.LittleEndian.Uint32(tail[end+12:]))
	start = int64(binary.LittleEndian.Uint32(tail[end+16:]))

	if loc := end - 20; loc >= 0 && bytes.Equal(tail[loc:loc+4], []byte("PK\x06\x07")) {
		var rec [56]byte
		if _, err := r.ReadAt(rec[:], int64(binary.LittleEndian.Uint64(tail[loc+8:]))); err != nil {
			return 0, 0, ErrFormat
		}
		if !bytes.Equal(rec[:4], []byte("PK\x06\x06")) {
			return 0, 0, ErrFormat
		}
		length = int64(binary.LittleEndian.Uint64(rec[40:]))
		start = int64(binary.LittleEndian.Uint64(rec[48:]))
	}
	if start < 0 || length < 0 || start > size-length {
		return 0, 0, ErrFormat
	}
	return start, length, nil
}

// Read unpacks one entry, refusing anything larger than limit bytes.
func Read(r io.ReaderAt, e Entry, limit uint64) ([]byte, error) {
	if e.Size > limit || e.Packed > limit {
		return nil, fmt.Errorf("%s is unexpectedly large", e.Name)
	}
	out := bytes.NewBuffer(make([]byte, 0, e.Size))
	if err := Unpack(r, e, out, limit); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Unpack streams one entry to w. What was written is only valid when it returns no error.
func Unpack(r io.ReaderAt, e Entry, w io.Writer, limit uint64) error {
	if e.Size > limit || e.Packed > limit {
		return fmt.Errorf("%s is unexpectedly large", e.Name)
	}
	var head [30]byte
	if _, err := r.ReadAt(head[:], int64(e.Offset)); err != nil || !bytes.Equal(head[:2], []byte("PK")) {
		return ErrFormat
	}
	skip := 30 + int64(binary.LittleEndian.Uint16(head[26:])) + int64(binary.LittleEndian.Uint16(head[28:]))
	var src io.Reader = io.NewSectionReader(r, int64(e.Offset)+skip, int64(e.Packed))

	switch e.Method {
	case methodStore:
	case methodDeflate:
		src = flate.NewReader(src)
	case methodZstd:
		dec, err := zstd.NewReader(src, zstd.WithDecoderConcurrency(1))
		if err != nil {
			return err
		}
		defer dec.Close()
		src = dec
	default:
		return fmt.Errorf("%s uses unsupported compression (%d)", e.Name, e.Method)
	}
	sum := crc32.New(castagnoli)
	if _, err := io.CopyN(io.MultiWriter(w, sum), src, int64(e.Size)); err != nil {
		return fmt.Errorf("could not unpack %s: %w", e.Name, err)
	}
	if sum.Sum32() != e.CRC {
		return fmt.Errorf("%s failed its checksum", e.Name)
	}
	return nil
}
