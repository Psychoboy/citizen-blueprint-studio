package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"citizen-blueprint-studio/internal/generate"
	"citizen-blueprint-studio/internal/owned"
)

func TestBlueprintFilters(t *testing.T) {
	o := &opened{owned: map[string]bool{"a": true}, blueprints: []generate.Blueprint{
		{Tag: "a", Name: "Guard", Type: "Shield", Maker: "Unknown", Missions: []string{"Patrol", "Patrol Pyro"}},
		{Tag: "b", Name: "Zap", Type: "Other", Maker: "Behring", Missions: []string{"Patrol Pyro"}},
		{Tag: "c", Name: "Zap Two", Type: "Cooler", Maker: "aegis", Materials: []string{"Gold", "Tin"}},
	}}
	for want, f := range map[string]blueprintFilter{
		"a,b,c": {},
		"a,b":   {mission: "pyro pat"},
		"a":     {mission: "Patrol"},
		"b":     {mission: "Patrol Pyro", owned: "missing"},
		"c":     {text: "zap", maker: "aegis", material: "Tin"},
		"":      {kind: "Shield", maker: "Behring"},
	} {
		p := o.search(f, 0)
		if got := tags(p.Rows); strings.ReplaceAll(got, " ", ",") != want || p.Total != len(p.Rows) || p.All != 3 || p.Owned != 1 {
			t.Errorf("%+v: got %q, %+v", f, got, p)
		}
	}
	want := blueprintChoices{[]string{"Cooler", "Shield", "Other"}, []string{"aegis", "Behring", "Unknown"}, []string{"Patrol", "Patrol Pyro"}, []string{"Gold", "Tin"}}
	if got := o.choices(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestImportAndExport(t *testing.T) {
	f := follow(t)
	send := func(text string) (r importResult) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"file": text})
		call(t, f.h, "POST", live+"blueprints/import", string(body), &r)
		return r
	}
	r := send("name,type\nGuard [MIL-S1-B],Shield\nTwin,\nTwin,\nMystery,\n")
	if r.Added != 1 || r.Total != 4 || !slices.Equal(r.Unclear, []string{"Twin"}) || !slices.Equal(r.Unknown, []string{"Mystery"}) {
		t.Errorf("got %+v", r)
	}
	f.owned("A")
	// The tag wins over a name that could mean two blueprints, which then is not unclear any more.
	r = send(`{"blueprints":[{"tag":"D","name":"Twin","completed":true},{"tag":"B","name":"Shield","completed":false}]}`)
	if f.owned("A", "D"); r.Added != 1 {
		t.Errorf("got %+v", r)
	}
	if r = send("name\nTwin"); len(r.Unclear) != 0 || r.Added != 0 {
		t.Errorf("got %+v", r)
	}

	f.Server.owned.Set(f.Config.Get().DataDir, f.Config.Get().Channels[0], true, "Retired")
	for _, format := range []string{"json", "csv"} {
		var file exportFile
		call(t, f.h, "GET", live+"blueprints/export?format="+format, "", &file)
		list, err := owned.ParseFile(file.Text)
		if err != nil || !strings.HasSuffix(file.Name, "."+format) || !slices.Equal(list, []owned.Entry{{Tag: "A", Name: "Guard"}, {Tag: "D", Name: "Twin"}, {Tag: "Retired", Name: "Retired"}}) {
			t.Errorf("%s: %+v, %v", file.Name, list, err)
		}
	}
	f.Server.owned.Set(f.Config.Get().DataDir, f.Config.Get().Channels[0], true, "R")
	var file exportFile
	call(t, f.h, "GET", live+"blueprints/export?format=scmdb", "", &file)
	if !strings.Contains(file.Text, `"exportSchemaVersion":1,`) || !strings.HasSuffix(file.Text, `"missions":[],"blueprints":[{"productName":"Guard","tag":"A"},{"productName":"Twin","tag":"D"},{"productName":"Retired","tag":"Retired"}]}`) {
		t.Errorf("SCMDB file: %s", file.Text)
	}
	if w := sendRaw(f.h, `{"file":"nothing here"}`); w != 422 {
		t.Errorf("a file without blueprints gave %d", w)
	}
}

func sendRaw(h http.Handler, body string) int {
	return send(h, "POST", live+"blueprints/import", "127.0.0.1:17423", "", body).Code
}
