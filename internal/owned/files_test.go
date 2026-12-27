package owned

import (
	"slices"
	"testing"
	"time"
)

func TestFilesReadBack(t *testing.T) {
	list := []Entry{{"BP_a", `Ripper "Sunblock" SMG`, "FPS weapon"}, {"BP_b", "Amon & Reese, S1", "Ship weapon"}}
	asJSON, err := JSON(list, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	asCSV, err := CSV(list)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{Tag: "BP_a", Name: list[0].Name}, {Tag: "BP_b", Name: list[1].Name}}
	for _, text := range []string{asJSON, asCSV} {
		if got, err := ParseFile(text); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s\ngave %+v, %v", text, got, err)
		}
	}
	empty, _ := JSON(nil, time.Now())
	if got, err := ParseFile(empty); err != nil || len(got) != 0 {
		t.Errorf("an empty list gave %+v, %v", got, err)
	}
}

func TestFilesOfOtherPrograms(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []Entry
	}{
		"scmdb json":    {`{"version":5,"missions":[{"hash":"x"}],"blueprints":[{"tag":"a","name":"A","completed":true},{"tag":"b","name":"B","completed":false,"favorite":true}]}`, []Entry{{Tag: "a", Name: "A"}}},
		"scmdb import":  {`{"exportSchemaVersion":1,"missions":[],"blueprints":[{"productName":"A","tag":"a"}]}`, []Entry{{Tag: "a", Name: "A"}}},
		"smart citizen": {"name,type\nA [MIL-S1-B],Shield\n\n", []Entry{{Name: "A [MIL-S1-B]"}}},
		"scmdb table":   {"\ufeffName;In-game Name;Default;Owned\r\nA;;no;yes\r\nB;;no;no\r\nC;Real C;yes;yes\r\n", []Entry{{Name: "A"}, {Name: "Real C"}}},
	} {
		if got, err := ParseFile(c.text); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
	for _, bad := range []string{"", "  ", "{", "[]", `{"missions":[]}`, "Key,Custom\na,b", "Name,Default\nA,no"} {
		if got, err := ParseFile(bad); err == nil {
			t.Errorf("%q gave %+v", bad, got)
		}
	}
}
