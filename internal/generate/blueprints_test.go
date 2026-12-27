package generate

import (
	"reflect"
	"slices"
	"testing"

	"citizen-blueprint-studio/internal/gamedata"
)

func TestBlueprintFacts(t *testing.T) {
	text := func(k string) (string, bool) {
		v, ok := map[string]string{
			"item_namea": "A", "item_desca": `Item Type: Rifle\nManufacturer: Bolt Co. \nSize: 1`,
			"item_nameb": "B", "item_descb": "No maker here", "item_namec": "C",
			"maker_empty": "<= PLACEHOLDER =>", "maker_real": "Behring ", "maker_bolt": "Bolt Co.",
			"t1": "<EM4>Hit</EM4> ~mission(Location|Address) now", "t2": "~mission(Contractor|BlackBoxRecoverTitleEasy)",
		}[k]
		return v, ok
	}
	data := &gamedata.Data{
		Blueprints: []gamedata.Blueprint{{Tag: "C", NameKey: "item_NameC", MakerKey: "maker_real"}, {Tag: "B", NameKey: "item_NameB", Kind: "WeaponAttachment.Magazine", MakerKey: "maker_empty"},
			{Tag: "A", NameKey: "item_NameA", Kind: "WeaponPersonal.Medium", MakerKey: "maker_empty", Recipe: gamedata.Recipe{Seconds: 630, Choose: 1, Parts: []gamedata.Part{
				{NameKey: "maker_empty", Materials: []gamedata.Material{{NameKey: "item_NameA", SCU: 0.42, MinQuality: 500}, {NameKey: "maker_bolt", Count: 58, MinQuality: 1}},
					Effects: []gamedata.Effect{{NameKey: "item_NameB", From: 0.925, To: 1.1}, {NameKey: "item_NameC", From: -2, To: 2, Add: true, Best: 900}}}}}}},
		Pools:     map[string]gamedata.Pool{"p": {Items: []int{1, 2}}, "q": {Items: []int{2}}},
		Contracts: []gamedata.Contract{{TitleKey: "T1", Rewards: []gamedata.Reward{{Pool: "p"}, {Pool: "q"}}}, {TitleKey: "T2", Rewards: []gamedata.Reward{{Pool: "q"}}}, {TitleKey: "Gone", Rewards: []gamedata.Reward{{Pool: "p"}}}},
	}
	in := Input{Language: text, English: text, Data: data}
	recipe := Recipe{"10 min 30 s", 1, []Part{{"Part", "0.42 SCU (quality 500 or better) A or 58x Bolt Co.", "B -7.5% to +10%, C -2 to +2 (best from quality 900)"}}}
	if got := in.Recipe("A"); !reflect.DeepEqual(got, recipe) {
		t.Errorf("got %+v", got)
	}
	got := in.Run().Blueprints
	want := []Blueprint{
		{"A", "A", "A", "FPS weapon", "Bolt Co.", []string{"Black Box Recover Easy", "Hit ... now"}, []string{"A", "Bolt Co."}},
		{"B", "B", "B", "FPS ammo", "Unknown", []string{"Hit ... now"}, nil},
		{"C", "C", "C", "Other", "Behring", nil, nil},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestSources(t *testing.T) {
	data := facts()
	contract := func(place string, chance float64) gamedata.Contract {
		return gamedata.Contract{TitleKey: "T", Place: place, Flags: []string{"Chain"}, Rep: 1500, RankKey: "RepStanding_Security_Rank1", Cooldown: gamedata.Cooldown{Personal: 60},
			GiverKey: "giver", Fee: 5000, Illegal: true, Items: []gamedata.Item{{NameKey: "item_NameDrill", Amount: int(chance * 4)}, {NameKey: "item_NameRifle", Amount: 1}}, Alone: place == "Nyx", Systems: []string{place},
			Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}, {Pool: "q", Chance: chance}}}
	}
	data.Contracts = []gamedata.Contract{contract("Pyro", 0.5), contract("Nyx", 1), {TitleKey: "Old_T", Rewards: []gamedata.Reward{{Pool: "p", Chance: 1}}}}
	text := func(k string) (string, bool) {
		if k == "giver" {
			return "Bolt Guild", true
		}
		v, ok := game[k]
		return v, ok
	}
	in := Input{Language: text, Data: data, Owned: map[string]bool{"BP_gun": true}}
	want := []Source{{"Job", []string{"From: Bolt Guild", "Type: Other", "Where: Nyx, Pyro", "Chance of a blueprint: 50-100%", "Possible blueprints: 1, you are missing 1", "Blueprint rank: 0-1", "Item rewards: 2-4x Drill, Rifle",
		"Cooldown: 1 h", "Entry fee: 5,000 aUEC", "Trainee: 1,500 Rep (Security)", "Notes: cannot be shared in some versions, illegal, part of a chain"}}}
	if got := in.Sources("BP_miner"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	if got := in.Sources("BP_other"); len(got) != 0 {
		t.Errorf("got %q", got)
	}

	m, about, places := in.Mission("Job")
	if m.Title != "Job" || about != "" || !slices.Contains(m.Details, "Possible blueprints: 3, you are missing 2") {
		t.Errorf("got %q, %q", m, about)
	}
	if len(places) != 0 {
		t.Errorf("got %v", places)
	}
	data.Contracts[0].Rewards = data.Contracts[0].Rewards[:1]
	if _, _, places = in.Mission("Job"); !reflect.DeepEqual(places, map[string]string{"BP_miner": "Nyx"}) {
		t.Errorf("got %v", places)
	}
	list := (&generator{Input: in}).missionList()
	if len(list) != 2 || !reflect.DeepEqual(list[0], Mission{"Job", []string{"Bolt Guild"}, []string{"Other"}, []string{"Nyx", "Pyro"}, 1500, []string{"BP_gun", "BP_shield", "BP_miner"}, []string{"Drill", "Rifle"}}) {
		t.Errorf("got %+v", list)
	}
}
