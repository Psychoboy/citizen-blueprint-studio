package generate

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"citizen-blueprint-studio/internal/gamedata"
)

var game = map[string]string{
	"item_nameshld_a_s01":             "Guard ",
	"item_descshld_a_s01":             `Item Type: Shield Generator\nSize: 1\nGrade: B\nClass: Military\n\nText`,
	"item_nameshld_a_s01_short":       "Grd",
	"item_name_shld_b":                "Relic",
	"item_desc_shld_b":                `Size: 2\nGrade: Bespoke\nClass: Stealth\n`,
	"item_nameshld_c":                 "Unknown",
	"item_descshld_c":                 `Size: 2\nGrade: N/A\nClass: Stealth\n`,
	"item_namegun":                    "Zap",
	"item_descgun":                    `Item Type: Laser Cannon\nSize: 3\n`,
	"item_namedrill":                  "Drill",
	"item_descdrill":                  `Item Type: Mining Laser\nSize: 3\n`,
	"item_namemisl_s02_em_x":          "Dart",
	"item_descmisl_s02_em_x":          `Tracking Signal: Electromagnetic \nSize: 2  \n`,
	"item_namemisl_s04_ir_nodesc":     "Spear",
	"item_namerack":                   "Holder",
	"item_descrack":                   `Item Type: Bomb Rack \nSize: S5\n`,
	"item_namerifle":                  "Rifle",
	"item_descrifle":                  `Item Type: Assault Rifle\nClass: Energy (Laser)\n`,
	"item_nameminer":                  "S0 Helix",
	"t":                               "Job",
	"d":                               "Do it",
	"d2":                              "Other",
	"old_t":                           "Old job",
	"old_d":                           "Old text",
	"repstanding_security_rank1":      "Trainee",
	"repscope_security_name":          "Security",
	"repscope_contractor_rank1":       "Contractor",
	"repscope_contractor_name":        "Contractor",
	"item_namemisl_s02_em_x_unparsed": "",
}

func run(data *gamedata.Data, change func(*Input)) map[string]string {
	text := func(k string) (string, bool) { v, ok := game[k]; return v, ok }
	in := Input{Language: text, English: text, Data: data, Tags: DefaultTags(), Missions: DefaultMissions()}
	for k := range game {
		if IsItemName(k) {
			in.Names = append(in.Names, k)
		}
	}
	if change != nil {
		change(&in)
	}
	return in.Run().Text
}

func TestTags(t *testing.T) {
	want := map[string]string{
		"item_nameshld_a_s01":         "Guard [MIL-S1-B]",
		"item_nameshld_a_s01_short":   "Grd [MIL-S1-B]",
		"item_name_shld_b":            "Relic [STH-S2-B]",
		"item_namegun":                "Zap [E-S3]",
		"item_namemisl_s02_em_x":      "Dart [EM-S2]",
		"item_namemisl_s04_ir_nodesc": "Spear [IR-S4]",
		"item_namerack":               "Holder [BRK-S5]",
	}
	if got := run(nil, nil); !maps.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	got := run(nil, func(in *Input) {
		in.Tags.Components.Format = "<{size}> {name}"
		in.Tags.Weapons.On = false
		in.Tags.Labels["Electromagnetic"] = "Magnet"
	})
	if got["item_nameshld_a_s01"] != "<S1> Guard" || got["item_namegun"] != "" || got["item_namemisl_s02_em_x"] != "Dart [Magnet-S2]" {
		t.Errorf("got %v", got)
	}
}

func TestTagsAreChecked(t *testing.T) {
	for _, bad := range []string{"{class}", "{name} {damage}", "{name} {", "{name}\r\nx=y", strings.Repeat("x", 200) + "{name}"} {
		tags := DefaultTags()
		tags.Components.Format = bad
		if tags.Validate() == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	tags := Tags{Labels: map[string]string{"Military": "M", "Bogus": "x"}}
	if err := tags.Validate(); err != nil || tags.Labels["Military"] != "M" || tags.Labels["Stealth"] != "STH" || tags.Labels["Bogus"] != "" || tags.Weapons.Format == "" {
		t.Errorf("got %+v, %v", tags, err)
	}
	tags.Labels["Military"] = "<EM4>"
	if tags.Validate() == nil {
		t.Error("a label with markup was accepted")
	}
}

func facts() *gamedata.Data {
	return &gamedata.Data{
		Blueprints: []gamedata.Blueprint{{Tag: "BP_shield", NameKey: "item_NameSHLD_A_S01"}, {Tag: "BP_gun", NameKey: "item_NameGun"}, {Tag: "BP_CRAFT_No_Name"}, {Tag: "BP_miner", NameKey: "item_NameMiner"}},
		Pools:      map[string]gamedata.Pool{"p": {Name: "x", Items: []int{1, 0}}, "q": {Name: "BP_Rewards_Rank0to1", Items: []int{3, 2}}},
	}
}

func same(t *testing.T, got map[string]string, key, want string) {
	t.Helper()
	if got[key] != want {
		t.Errorf("%s\n got %s\nwant %s", key, got[key], want)
	}
}

func TestMission(t *testing.T) {
	data := facts()
	data.Contracts = []gamedata.Contract{{TitleKey: "T", DescKey: "D", Name: "X_Nyx", Place: "Nyx", Flags: []string{"Chain"}, Difficulty: [4]int{3, 4, 0, 7}, Cooldown: gamedata.Cooldown{Personal: 2880, Abandoned: 60},
		Rep: 1500, Penalty: -100, RankKey: "RepStanding_Security_Rank1", Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}}}}
	got := run(data, func(in *Input) { in.Owned = map[string]bool{"BP_gun": true} })
	same(t, got, "t", "Job <EM4>[BP]</EM4> <EM4>[1,500 Rep]</EM4>")
	same(t, got, "d", `Do it\n\n<EM3>POTENTIAL BLUEPRINTS</EM3>\n- Guard [MIL-S1-B]\n- Zap <EM4>[Owned]</EM4>\n\n<EM3>MISSION DETAILS</EM3>\n<EM4>Mission Type:</EM4> Chain`+
		`\n<EM4>Difficulty (1-7):</EM4> Combat 3/7 | Complexity 4/7 | Knowledge 7/7\n<EM4>Cooldown:</EM4> 2 d (abandon: 1 h)\n<EM4>Trainee:</EM4> 1,500 Rep (Security)`+
		`\n<EM4>Failure Penalty:</EM4> -100 Rep\n<EM4>Blueprint Reward:</EM4> Guaranteed`)

	all := map[string]bool{"BP_gun": true, "BP_shield": true}
	same(t, run(data, func(in *Input) { in.Owned = all }), "t", "Job <EM4>[BP Complete]</EM4> <EM4>[1,500 Rep]</EM4>")
	got = run(data, func(in *Input) { in.Owned, in.Missions = all, Missions{Blueprints: true} })
	same(t, got, "t", "")
	same(t, got, "d", `Do it\n\n<EM3>POTENTIAL BLUEPRINTS</EM3>\n- Guard\n- Zap\n\n<EM3>MISSION DETAILS</EM3>\n<EM4>Blueprint Reward:</EM4> Guaranteed`)
	if got = run(data, func(in *Input) { in.Missions = Missions{} }); got["d"] != "" || got["t"] != "" {
		t.Errorf("everything off still changed %v", got)
	}
}

func TestVersionsOfOneMission(t *testing.T) {
	data := facts()
	base := gamedata.Contract{TitleKey: "T", DescKey: "D", Rep: 50, RankKey: "RepScope_Contractor_Rank1"}
	stanton, pyro, none := base, base, base
	stanton.Name, stanton.Place, stanton.Rewards = "Job_Stanton", "Stanton", []gamedata.Reward{{Pool: "p", Chance: 0.25}}
	pyro.Name, pyro.Place, pyro.Rewards, pyro.Rep, pyro.Cooldown.Personal = "Job_Pyro", "Pyro", []gamedata.Reward{{Pool: "q", Chance: 0.5}}, 1000, 45
	none.Name, none.Place = "Job_Nyx", "Nyx"
	data.Contracts = []gamedata.Contract{pyro, none, stanton}
	got := run(data, nil)
	same(t, got, "t", "Job <EM4>[BP?]</EM4> <EM4>[50-1,000 Rep]</EM4>")
	same(t, got, "d", `Do it\n\n<EM3>POTENTIAL BLUEPRINTS</EM3>\n<EM4>[Pyro, Rank 0-1]</EM4>\n- Helix\n- No Name\n\n<EM4>[Stanton]</EM4>\n- Guard [MIL-S1-B]\n- Zap\n\n<EM3>MISSION DETAILS</EM3>`+
		`\n<EM4>Mission Type:</EM4> Standard\n<EM4>Cooldown:</EM4> Stanton, Nyx: None; Pyro: 45 min\n<EM4>Contractor:</EM4> 50 Rep\n<EM4>Contractor:</EM4> 1,000 Rep`+
		`\n<EM4>Blueprint Reward:</EM4> 50% chance (Stanton, Pyro only)\n\n<EM4>? = only the Stanton, Pyro variants award blueprints</EM4>`)
}

func TestNoteNamesTheVersionsWithBlueprints(t *testing.T) {
	yes := gamedata.Contract{TitleKey: "T", DescKey: "D", Name: "Job_Booze_16SCU", Place: "Nyx", Rep: 100, Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}}}
	for _, x := range []struct {
		name, place string
		rep         int
		which, who  string
	}{
		{"Job_Wood_24SCU", "Nyx", 100, "16SCU", "the 16SCU variant awards"},
		{"Job_Wood_16SCU", "Pyro", 100, "Nyx", "the Nyx variant awards"},
		{"Job_Wood_16SCU", "Nyx", 400, "100 Rep", "the 100 Rep variant awards"},
		{"Job_Wood_16SCU", "Nyx", 100, "some variants", "some variants award"},
	} {
		no := yes
		no.Name, no.Place, no.Rep, no.Rewards = x.name, x.place, x.rep, nil
		data := facts()
		data.Contracts = []gamedata.Contract{no, yes}
		want := `<EM4>Blueprint Reward:</EM4> 100% chance (` + x.which + ` only)\n\n<EM4>? = only ` + x.who + ` blueprints</EM4>`
		if got := run(data, nil); !strings.HasSuffix(got["d"], want) {
			t.Errorf("got %s\nwant %s", got["d"], want)
		}
	}
}

func TestSharedDescriptionPrefersBlueprints(t *testing.T) {
	data := facts()
	data.Contracts = []gamedata.Contract{{TitleKey: "Old_T", DescKey: "D"}, {TitleKey: "T", DescKey: "D", Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}}}, {TitleKey: "T", DescKey: "T"}, {TitleKey: "Gone", DescKey: "Gone_D"}}
	got := run(data, nil)
	if !strings.Contains(got["d"], "- Zap") || strings.Contains(got["t"], "DETAILS") {
		t.Errorf("got %v", got)
	}
	if slices.Contains(slices.Collect(maps.Keys(got)), "gone") {
		t.Error("text was made up for a mission the language file does not have")
	}
}

func TestOlderMissions(t *testing.T) {
	data := facts()
	data.Older = []gamedata.Older{{TitleKey: "Old_T", DescKey: "Old_D", Difficulty: 2, Rep: 50}, {TitleKey: "Old_T", DescKey: "Old_D", Difficulty: 4, Rep: 100, Cooldown: gamedata.Cooldown{Personal: 90}}}
	got := run(data, nil)
	same(t, got, "old_t", "Old job <EM4>[50-100 Rep]</EM4>")
	same(t, got, "old_d", `Old text\n\n<EM3>MISSION DETAILS</EM3>\n<EM4>Mission Type:</EM4> Standard\n<EM4>Difficulty (1-7):</EM4> 2-4/7\n<EM4>Cooldown:</EM4> None or 1 h 30 min\n<EM4>Rep:</EM4> 50-100`)

	data.Older = append(data.Older, gamedata.Older{TitleKey: "Old_T", DescKey: "D2", Haul: true})
	data.Contracts = []gamedata.Contract{{TitleKey: "Old_T", DescKey: "D", Rep: 10, Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}}}}
	got = run(data, nil)
	same(t, got, "old_t", "Old job <EM4>[BP?]</EM4> <EM4>[10 Rep]</EM4>")
	if got["old_d"] != "" || got["d2"] == "" {
		t.Errorf("only hauls keep their info under a [BP] title: %v", got)
	}
}
