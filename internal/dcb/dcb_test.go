package dcb_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"citizen-blueprint-studio/internal/dcb"
	"citizen-blueprint-studio/internal/dcb/dcbtest"
)

const id = "0a1b2c3d-4e5f-6071-8293-a4b5c6d7e8f9"

func sample() []byte {
	return dcbtest.Build([]dcbtest.Struct{
		{Name: "Base", Fields: []dcbtest.Field{{Name: "label", Kind: dcb.String}, {Name: "on", Kind: dcb.Bool}}},
		{Name: "Part", Fields: []dcbtest.Field{{Name: "n", Kind: dcb.Int32}}},
		{Name: "Thing", Parent: "Base", Fields: []dcbtest.Field{
			{Name: "ratio", Kind: dcb.Float}, {Name: "part", Kind: dcb.Inline, Struct: "Part"}, {Name: "far", Kind: dcb.Strong, Struct: "Base"},
			{Name: "parts", Kind: dcb.Inline, Array: true, Struct: "Part"}, {Name: "mixed", Kind: dcb.Strong, Array: true, Struct: "Base"},
			{Name: "words", Kind: dcb.Locale, Array: true}, {Name: "link", Kind: dcb.Reference, Struct: "Thing"},
		}},
	}, []dcbtest.Record{{Name: "Thing.One", File: "libs/one.xml", ID: id, Object: dcbtest.Object{Type: "Thing", Fields: map[string]any{
		"label": strings.Repeat("long ", 50), "on": true, "ratio": 0.25, "link": dcbtest.Ref(id), "words": []string{"@a", "@b"},
		"part":  dcbtest.Object{Type: "Part", Fields: map[string]any{"n": -7}},
		"far":   dcbtest.Object{Type: "Base", Fields: map[string]any{"label": "far away"}},
		"parts": []dcbtest.Object{{Type: "Part", Fields: map[string]any{"n": 1}}, {Type: "Part", Fields: map[string]any{"n": 2}}},
		"mixed": []dcbtest.Object{{Type: "Base", Fields: map[string]any{"label": "b"}}, {Type: "Part", Fields: map[string]any{"n": 3}}},
	}}}})
}

func TestReadsEveryKindOfField(t *testing.T) {
	raw := sample()
	db, err := dcb.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	r, ok := db.Record(id)
	if !ok || r.Name != "Thing.One" || r.File() != "libs/one.xml" || r.Type() != "Thing" {
		t.Fatalf("got %+v, %v", r, ok)
	}
	if r.Text("label") != strings.Repeat("long ", 50) || !r.Bool("on") || r.Number("ratio") != 0.25 || r.Ref("link") != id {
		t.Error("simple fields are wrong")
	}
	if r.Object.Object("part").Number("n") != -7 || r.Object.Object("far").Text("label") != "far away" {
		t.Error("nested structs are wrong")
	}
	if p := r.Objects("parts"); len(p) != 2 || p[1].Number("n") != 2 {
		t.Errorf("inline array: %v", p)
	}
	if m := r.Objects("mixed"); len(m) != 2 || m[0].Text("label") != "b" || m[1].Type() != "Part" || m[1].Number("n") != 3 {
		t.Errorf("pointer array: %v", m)
	}
	if !slices.Equal(r.Texts("words"), []string{"@a", "@b"}) {
		t.Errorf("text array: %q", r.Texts("words"))
	}
	if none := r.Object.Object("nope"); none.OK() || none.Text("x") != "" || none.Objects("x") != nil || r.Number("label") != 0 {
		t.Error("missing fields must read as empty")
	}
	if got := db.Missing("Thing", "label", "nope"); !slices.Equal(got, []string{"Thing.nope"}) {
		t.Errorf("got %v", got)
	}
	if got := db.Missing("Gone", "x"); !slices.Equal(got, []string{"Gone"}) {
		t.Errorf("got %v", got)
	}
	if db.Err() != nil {
		t.Error(db.Err())
	}
}

func TestDamagedDatabase(t *testing.T) {
	raw := sample()
	for _, bad := range [][]byte{nil, raw[:100], raw[:len(raw)-1], append(slices.Clone(raw), 0), bytes.Repeat([]byte{0xFF}, 500)} {
		if _, err := dcb.Open(bytes.NewReader(bad), int64(len(bad))); !errors.Is(err, dcb.ErrFormat) {
			t.Errorf("%d bytes: %v", len(bad), err)
		}
	}
}
