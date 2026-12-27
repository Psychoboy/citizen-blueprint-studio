package server

import (
	"reflect"
	"strings"
	"testing"

	"citizen-blueprint-studio/internal/generate"
)

func TestMissionFilters(t *testing.T) {
	o := &opened{owned: map[string]bool{"a": true}, missions: []generate.Mission{
		{Title: "Patrol", Givers: []string{"Guild"}, Types: []string{"Mercenary"}, Systems: []string{"Nyx", "Pyro"}, Rep: 50, Blueprints: []string{"a"}},
		{Title: "Patrol Pyro", Givers: []string{"Unknown"}, Types: []string{"Other"}, Systems: []string{"Pyro"}, Rep: 90, Blueprints: []string{"a", "b", "c"}},
		{Title: "Tow", Givers: []string{"Guild", "Miles"}, Types: []string{"Delivery"}, Items: []string{"MG Scrip"}},
	}}
	for _, c := range []struct {
		want   string
		filter missionFilter
	}{
		{"Patrol,Patrol Pyro,Tow", missionFilter{}},
		{"Patrol", missionFilter{text: "Patrol"}},
		{"Patrol,Patrol Pyro", missionFilter{text: "patrol"}},
		{"Patrol,Tow", missionFilter{text: "guild"}},
		{"Tow", missionFilter{giver: "Guild", kind: "Delivery"}},
		{"Patrol Pyro,Patrol,Tow", missionFilter{sort: "missing"}},
		{"Patrol Pyro,Patrol", missionFilter{sort: "rep", system: "Pyro", rewards: "any"}},
		{"Patrol Pyro", missionFilter{rewards: "missing"}},
		{"Tow", missionFilter{rewards: "items"}},
		{"Tow", missionFilter{text: "scrip"}},
		{"", missionFilter{system: "Stanton"}},
	} {
		p := o.searchMissions(c.filter, 0)
		var titles []string
		for _, r := range p.Rows {
			titles = append(titles, r.Title)
		}
		if got := strings.Join(titles, ","); got != c.want || p.Total != len(p.Rows) {
			t.Errorf("%+v: got %q", c.filter, got)
		}
	}
	if p := o.searchMissions(missionFilter{}, 2); p.Total != 3 || len(p.Rows) != 1 {
		t.Errorf("got %+v", p)
	}
	if p := o.searchMissions(missionFilter{}, 9); p.Total != 3 || len(p.Rows) != 0 {
		t.Errorf("got %+v", p)
	}
	want := missionChoices{[]string{"Guild", "Miles", "Unknown"}, []string{"Delivery", "Mercenary", "Other"}, []string{"Nyx", "Pyro"}}
	if got := o.missionChoices(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestMissionsAndBlueprintsLink(t *testing.T) {
	f := follow(t)
	f.Server.owned.Set(f.Config.Get().DataDir, f.Config.Get().Channels[0], true, "A")
	var sources []generate.Source
	call(t, f.h, "GET", live+"blueprints/A/missions", "", &sources)
	if len(sources) != 1 || sources[0].Title != "Job" {
		t.Fatalf("got %+v", sources)
	}
	var d missionDetails
	call(t, f.h, "GET", live+"missions/details?title=Job", "", &d)
	if d.Title != "Job" || d.Text != "Do it" || len(d.Blueprints) != 2 || !d.Blueprints[0].Owned || d.Blueprints[1].Owned {
		t.Errorf("got %+v", d)
	}
	call(t, f.h, "GET", live+"missions/details?title=Gone", "", &d)
}
