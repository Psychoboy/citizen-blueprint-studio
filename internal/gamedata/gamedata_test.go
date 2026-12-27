package gamedata

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"citizen-blueprint-studio/internal/dcb"
	"citizen-blueprint-studio/internal/dcb/dcbtest"
)

type (
	f = dcbtest.Field
	m = map[string]any
	o = dcbtest.Object
)

func id(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }

func ref(n int) dcbtest.Ref { return dcbtest.Ref(id(n)) }

func layout() []dcbtest.Struct {
	text, loc, enum := dcb.String, dcb.Locale, dcb.String
	list := func(name, of string) f { return f{Name: name, Kind: dcb.Inline, Array: true, Struct: of} }
	ptrs := func(name, of string) f { return f{Name: name, Kind: dcb.Strong, Array: true, Struct: of} }
	in := func(name, of string) f { return f{Name: name, Kind: dcb.Inline, Struct: of} }
	flag := func(name string) f { return f{Name: name, Kind: dcb.Bool} }
	link := func(name string) f { return f{Name: name, Kind: dcb.Reference, Struct: "Any"} }
	contract := []f{flag("notForRelease"), {Name: "debugName", Kind: text}, link("template"), in("paramOverrides", "ContractParamOverrides"),
		list("subContracts", "ContractParamOverrides"), ptrs("additionalPrerequisites", "Any"), in("contractResults", "ContractResults"), link("minStanding")}
	return []dcbtest.Struct{
		{Name: "Any"},
		{Name: "ContractPrerequisite_CompletedContractTags"},
		{Name: "ContractStringParam", Fields: []f{{Name: "param", Kind: enum}, {Name: "value", Kind: loc}}},
		{Name: "ContractBoolParam", Fields: []f{{Name: "param", Kind: enum}, flag("value")}},
		{Name: "ContractIntParam", Fields: []f{{Name: "param", Kind: enum}, {Name: "value", Kind: dcb.Int32}}},
		{Name: "ContractParamOverrides", Fields: []f{list("stringParamOverrides", "ContractStringParam"), list("boolParamOverrides", "ContractBoolParam"), list("intParamOverrides", "ContractIntParam"), link("missionTypeOverride")}},
		{Name: "ContractDifficulty", Fields: []f{{Name: "mechanicalSkill", Kind: enum}, {Name: "mentalLoad", Kind: enum}, {Name: "riskOfLoss", Kind: enum}, {Name: "gameKnowledge", Kind: enum}}},
		{Name: "SReputationAmountParams", Fields: []f{link("factionReputation"), link("reputationScope"), link("reward")}},
		{Name: "SReputationAmountListParams", Fields: []f{list("reputationAmounts", "SReputationAmountParams")}},
		{Name: "SReputationRewardAmount", Fields: []f{{Name: "reputationAmount", Kind: dcb.Int32}}},
		{Name: "SReputationStandingParams", Fields: []f{{Name: "displayName", Kind: loc}}},
		{Name: "ContractResult_LegacyReputation", Fields: []f{in("contractResultReputationAmounts", "SReputationAmountParams")}},
		{Name: "BlueprintRewards", Fields: []f{{Name: "chance", Kind: dcb.Float}, link("blueprintPool")}},
		{Name: "ContractResult_Item", Fields: []f{link("entityClass"), {Name: "amount", Kind: dcb.Int32}}},
		{Name: "ItemAwardEntityClass", Fields: []f{link("entityClass"), {Name: "amountToAward", Kind: dcb.Int32}}},
		{Name: "ItemAwardWeightings", Fields: []f{list("awards", "ItemAwardEntityClass")}},
		{Name: "ContractResult_ItemsWeighting", Fields: []f{list("itemAwardStructure", "ItemAwardWeightings")}},
		{Name: "ContractResults", Fields: []f{ptrs("contractResults", "Any"), {Name: "difficulty", Kind: dcb.Strong, Struct: "ContractDifficulty"}, {Name: "contractBuyInAmount", Kind: dcb.Int32}, {Name: "timeToComplete", Kind: dcb.Float}}},
		{Name: "ContractAvailability", Fields: []f{ptrs("prerequisites", "Any"), flag("onceOnly"), flag("hasPersonalCooldown"), {Name: "personalCooldownTime", Kind: dcb.Float}, {Name: "abandonedCooldownTime", Kind: dcb.Float}}},
		{Name: "CareerContract", Fields: contract},
		{Name: "ContractGeneratorHandler_Career", Fields: []f{flag("notForRelease"), {Name: "debugName", Kind: text}, link("factionReputation"), in("defaultAvailability", "ContractAvailability"), in("contractParams", "ContractParamOverrides"), list("contracts", "CareerContract")}},
		{Name: "ContractGenerator", Fields: []f{ptrs("generators", "Any")}},
		{Name: "MissionType", Fields: []f{{Name: "LocalisedTypeName", Kind: loc}}},
		{Name: "ContractPrerequisite_Locality", Fields: []f{link("localityAvailable")}},
		{Name: "ActiveContractSettings", Fields: []f{flag("canBeShared")}},
		{Name: "ContractClass_Contract", Fields: []f{in("additionalParams", "ActiveContractSettings")}},
		{Name: "ContractDisplayInfo", Fields: []f{{Name: "displayString", Kind: loc, Array: true}, flag("illegal"), link("type")}},
		{Name: "ContractTemplate", Fields: []f{{Name: "contractDisplayInfo", Kind: dcb.Strong, Struct: "ContractDisplayInfo"}, {Name: "contractClass", Kind: dcb.Strong, Struct: "Any"}}},
		{Name: "BlueprintReward", Fields: []f{link("blueprintRecord")}},
		{Name: "BlueprintPoolRecord", Fields: []f{list("blueprintRewards", "BlueprintReward")}},
		{Name: "CraftingProcess_Creation", Fields: []f{link("entityClass")}},
		{Name: "CraftingBlueprint", Fields: []f{{Name: "blueprintName", Kind: loc}, {Name: "processSpecificData", Kind: dcb.Strong, Struct: "Any"}, list("tiers", "CraftingBlueprintTier")}},
		{Name: "CraftingBlueprintTier", Fields: []f{in("recipe", "CraftingRecipe")}},
		{Name: "CraftingRecipe", Fields: []f{in("costs", "CraftingRecipeCosts")}},
		{Name: "TimeValue_Partitioned", Fields: []f{{Name: "days", Kind: dcb.Int32}, {Name: "hours", Kind: dcb.Int32}, {Name: "minutes", Kind: dcb.Int32}, {Name: "seconds", Kind: dcb.Int32}}},
		{Name: "CraftingRecipeCosts", Fields: []f{in("craftTime", "TimeValue_Partitioned"), {Name: "mandatoryCost", Kind: dcb.Strong, Struct: "Any"}}},
		{Name: "CraftingNameInfo", Fields: []f{{Name: "displayName", Kind: loc}}},
		{Name: "CraftingCost_Select", Fields: []f{ptrs("options", "Any"), {Name: "count", Kind: dcb.Int32}, in("nameInfo", "CraftingNameInfo"), ptrs("context", "Any")}},
		{Name: "SStandardCargoUnit", Fields: []f{{Name: "standardCargoUnits", Kind: dcb.Float}}},
		{Name: "CraftingCost_Resource", Fields: []f{link("resource"), {Name: "quantity", Kind: dcb.Strong, Struct: "Any"}, {Name: "minQuality", Kind: dcb.Int32}}},
		{Name: "CraftingCost_Item", Fields: []f{link("entityClass"), {Name: "quantity", Kind: dcb.Int32}, {Name: "minQuality", Kind: dcb.Int32}}},
		{Name: "ResourceType", Fields: []f{{Name: "displayName", Kind: loc}}},
		{Name: "CraftingGameplayPropertyDef", Fields: []f{{Name: "propertyName", Kind: loc}}},
		{Name: "CraftingCostContext_ResultGameplayPropertyModifiers", Fields: []f{{Name: "gameplayPropertyModifiers", Kind: dcb.Strong, Struct: "Any"}}},
		{Name: "CraftingGameplayPropertyModifiers_List", Fields: []f{ptrs("gameplayPropertyModifiers", "Any")}},
		{Name: "CraftingGameplayPropertyModifierCommon", Fields: []f{link("gameplayPropertyRecord"), ptrs("valueRanges", "Any")}},
		{Name: "CraftingGameplayPropertyModifierValueRange_Linear", Fields: []f{{Name: "modifierAtStart", Kind: dcb.Float}, {Name: "modifierAtEnd", Kind: dcb.Float}}},
		{Name: "CraftingGameplayPropertyModifierValueRange_LinearIntegerAdditive", Fields: []f{{Name: "additiveModifierAtStart", Kind: dcb.Int32}, {Name: "additiveModifierAtEnd", Kind: dcb.Int32}, {Name: "startQuality", Kind: dcb.Int32}}},
		{Name: "CraftingBlueprintRecord", Fields: []f{{Name: "blueprint", Kind: dcb.Strong, Struct: "CraftingBlueprint"}}},
		{Name: "SCItemLocalization", Fields: []f{{Name: "Name", Kind: loc}}},
		{Name: "SCItemManufacturer", Fields: []f{in("Localization", "SCItemLocalization")}},
		{Name: "SItemDefinition", Fields: []f{in("Localization", "SCItemLocalization"), {Name: "Type", Kind: enum}, {Name: "SubType", Kind: enum}, link("Manufacturer")}},
		{Name: "SAttachableComponentParams", Fields: []f{in("AttachDef", "SItemDefinition")}},
		{Name: "EntityClassDefinition", Fields: []f{ptrs("Components", "Any")}},
		{Name: "MissionBrokerEntry", Fields: []f{{Name: "title", Kind: loc}, {Name: "description", Kind: loc}, {Name: "missionDifficulty", Kind: dcb.Int32},
			list("missionResultReputationRewards", "SReputationAmountListParams"), link("linkedMission"), flag("tutorial"), flag("onceOnly"),
			flag("hasPersonalCooldown"), {Name: "personalCooldownTime", Kind: dcb.Float}, {Name: "abandonedCooldownTime", Kind: dcb.Float}}},
	}
}

func item(name string) o {
	return o{Type: "EntityClassDefinition", Fields: m{"Components": []o{{Type: "Any"}, {Type: "SAttachableComponentParams", Fields: m{
		"AttachDef": o{Type: "SItemDefinition", Fields: m{"Localization": o{Type: "SCItemLocalization", Fields: m{"Name": name}},
			"Type": "WeaponGun", "SubType": "Gun", "Manufacturer": ref(9)}}}}}}}
}

func blueprint(entity int) o {
	return o{Type: "CraftingBlueprintRecord", Fields: m{"blueprint": o{Type: "CraftingBlueprint", Fields: m{
		"blueprintName": "@LOC_EMPTY", "processSpecificData": o{Type: "CraftingProcess_Creation", Fields: m{"entityClass": ref(entity)}}}}}}
}

func strs(title, desc string) []o {
	var out []o
	for k, v := range map[string]string{"Title": title, "Description": desc} {
		if v != "" {
			out = append(out, o{Type: "ContractStringParam", Fields: m{"param": k, "value": v}})
		}
	}
	return out
}

func params(title, desc string) o {
	return o{Type: "ContractParamOverrides", Fields: m{"stringParamOverrides": strs(title, desc)}}
}

func pays(faction, reward int) o {
	return o{Type: "ContractResult_LegacyReputation", Fields: m{"contractResultReputationAmounts": o{Type: "SReputationAmountParams", Fields: m{"factionReputation": ref(faction), "reward": ref(reward)}}}}
}

func extract(t *testing.T, records []dcbtest.Record) *Data {
	t.Helper()
	raw := dcbtest.Build(layout(), records)
	d, err := Extract(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Missing) > 0 {
		t.Fatalf("missing %v", d.Missing)
	}
	return d
}

func TestExtract(t *testing.T) {
	full := o{Type: "CareerContract", Fields: m{
		"debugName": "Guild_Pyro_RegionB_Intro_Hard", "minStanding": ref(30), "template": ref(40),
		"paramOverrides": o{Type: "ContractParamOverrides", Fields: m{"stringParamOverrides": strs("@Own_Title", ""),
			"intParamOverrides": []o{{Type: "ContractIntParam", Fields: m{"param": "PersonalCooldownTime", "value": 90}}}}},
		"subContracts": []o{params("@Sub_Title", "@Sub_Desc"), params("", "@Ignored")},
		"contractResults": o{Type: "ContractResults", Fields: m{"contractBuyInAmount": 500, "timeToComplete": 20.0,
			"difficulty": o{Type: "ContractDifficulty", Fields: m{"mechanicalSkill": "Hard_PvE_5", "mentalLoad": "None", "riskOfLoss": "X_7"}},
			"contractResults": []o{{Type: "ContractResult_Item", Fields: m{"entityClass": ref(10), "amount": 2}}, {Type: "ContractResult_Item", Fields: m{"entityClass": ref(98), "amount": 2}},
				{Type: "ContractResult_ItemsWeighting", Fields: m{"itemAwardStructure": []o{{Type: "ItemAwardWeightings", Fields: m{"awards": []o{{Type: "ItemAwardEntityClass", Fields: m{"entityClass": ref(11), "amountToAward": 1}}}}}}}},
				pays(2, 21), pays(1, 20), pays(1, 22),
				{Type: "BlueprintRewards", Fields: m{"chance": 0.5, "blueprintPool": ref(12)}}, {Type: "BlueprintRewards", Fields: m{"chance": 1.0, "blueprintPool": ref(99)}}},
		}},
	}}
	d := extract(t, []dcbtest.Record{
		{Name: "Maker", ID: id(9), Object: o{Type: "SCItemManufacturer", Fields: m{"Localization": o{Type: "SCItemLocalization", Fields: m{"Name": "@maker_A"}}}}},
		{Name: "EntityClassDefinition.gun", ID: id(10), Object: item("@item_NameGun")},
		{Name: "EntityClassDefinition.nozzle", ID: id(11), Object: item("@item_NameNozzle")},
		{Name: "CraftingBlueprintRecord.BP_CRAFT_Gun", ID: id(13), Object: blueprint(10)},
		{Name: "CraftingBlueprintRecord.BP_CRAFT_Nozzle", ID: id(14), Object: blueprint(98)},
		{Name: "BlueprintPoolRecord.BP_Rewards_Rank1", ID: id(12), Object: o{Type: "BlueprintPoolRecord", Fields: m{"blueprintRewards": []o{
			{Type: "BlueprintReward", Fields: m{"blueprintRecord": ref(14)}}, {Type: "BlueprintReward", Fields: m{"blueprintRecord": ref(97)}}}}}},
		{Name: "Reward.A", ID: id(20), Object: o{Type: "SReputationRewardAmount", Fields: m{"reputationAmount": 100}}},
		{Name: "Reward.B", ID: id(21), Object: o{Type: "SReputationRewardAmount", Fields: m{"reputationAmount": 900}}},
		{Name: "Reward.C", ID: id(22), Object: o{Type: "SReputationRewardAmount", Fields: m{"reputationAmount": -50}}},
		{Name: "Rank", ID: id(30), Object: o{Type: "SReputationStandingParams", Fields: m{"displayName": "@Rank_2"}}},
		{Name: "Template", ID: id(40), Object: o{Type: "ContractTemplate", Fields: m{"contractDisplayInfo": o{Type: "ContractDisplayInfo", Fields: m{"type": ref(71), "displayString": []string{"@T_Title", "@LOC_EMPTY", "@T_Desc"}}}}}},
		{Name: "MissionLocality.RegionB", ID: id(70), Object: o{Type: "Any"}},
		{Name: "MissionType.Mercenary", ID: id(71), Object: o{Type: "MissionType", Fields: m{"LocalisedTypeName": "@type_Merc"}}},
		{Name: "ContractGenerator.G", ID: id(50), Object: o{Type: "ContractGenerator", Fields: m{"generators": []o{
			{Type: "ContractGeneratorHandler_Career", Fields: m{"debugName": "H", "factionReputation": ref(1),
				"contractParams": o{Type: "ContractParamOverrides", Fields: m{"stringParamOverrides": []o{{Type: "ContractStringParam", Fields: m{"param": "Contractor", "value": "@guild_from"}}},
					"boolParamOverrides": []o{{Type: "ContractBoolParam", Fields: m{"param": "Illegal", "value": true}}}}},
				"defaultAvailability": o{Type: "ContractAvailability", Fields: m{"onceOnly": true, "hasPersonalCooldown": true, "personalCooldownTime": 5.0, "abandonedCooldownTime": 15.0,
					"prerequisites": []o{{Type: "ContractPrerequisite_CompletedContractTags"}, {Type: "ContractPrerequisite_Locality", Fields: m{"localityAvailable": ref(70)}}}}},
				"contracts": []o{full, {Type: "CareerContract", Fields: m{"notForRelease": true, "paramOverrides": params("@Hidden", "@Hidden_Desc")}}}}},
			{Type: "ContractGeneratorHandler_Career", Fields: m{"notForRelease": true, "contracts": []o{{Type: "CareerContract", Fields: m{"paramOverrides": params("@Hidden", "")}}}}},
		}}}},
	})

	want := []Blueprint{{"BP_CRAFT_Gun", "item_NameGun", "WeaponGun.Gun", "maker_A", Recipe{}}, {"BP_CRAFT_Nozzle", "item_NameNozzle", "WeaponGun.Gun", "maker_A", Recipe{}}}
	if !reflect.DeepEqual(d.Blueprints, want) {
		t.Errorf("blueprints: %+v", d.Blueprints)
	}
	if p := d.Pools[id(12)]; p.Name != "BP_Rewards_Rank1" || !reflect.DeepEqual(p.Items, []int{1}) {
		t.Errorf("pool: %+v", p)
	}
	c := Contract{TitleKey: "Own_Title", DescKey: "T_Desc", Name: "Guild_Pyro_RegionB_Intro_Hard", Place: "Pyro Region B", Flags: []string{"Unique", "Chain", "Starter"},
		Difficulty: [4]int{5, 0, 7, 0}, Cooldown: Cooldown{90, 15}, Rep: 100, Penalty: -50, RankKey: "Rank_2", Rewards: []Reward{{id(12), 0.5}},
		GiverKey: "guild_from", KindKey: "type_Merc", Systems: []string{"Pyro"}, Illegal: true, Alone: true, Fee: 500, Minutes: 20, Items: []Item{{"item_NameGun", 2}, {"item_NameNozzle", 1}}}
	sub := c
	sub.TitleKey, sub.DescKey = "Sub_Title", "Sub_Desc"
	if !reflect.DeepEqual(d.Contracts, []Contract{c, sub}) {
		t.Errorf("contracts:\n got %+v\nwant %+v", d.Contracts, []Contract{c, sub})
	}
}

func TestOlderMissions(t *testing.T) {
	amount := func(scope, reward int) o {
		return o{Type: "SReputationAmountParams", Fields: m{"reputationScope": ref(scope), "reward": ref(reward)}}
	}
	mission := o{Type: "MissionBrokerEntry", Fields: m{"title": "@A_Title", "description": "@A_Desc", "missionDifficulty": 3, "onceOnly": true, "linkedMission": ref(8), "personalCooldownTime": 30.0,
		"missionResultReputationRewards": []o{
			{Type: "SReputationAmountListParams", Fields: m{"reputationAmounts": []o{amount(1, 20), amount(2, 20), amount(1, 20)}}},
			{Type: "SReputationAmountListParams", Fields: m{"reputationAmounts": []o{amount(1, 20)}}}}}}
	d := extract(t, []dcbtest.Record{
		{Name: "Reward.A", ID: id(20), Object: o{Type: "SReputationRewardAmount", Fields: m{"reputationAmount": 100}}},
		{Name: "MissionBrokerEntry.A", File: "libs/records/missionbroker/pu_missions/cargo/a.xml", ID: id(60), Object: mission},
		{Name: "MissionBrokerEntry.B", File: "libs/records/missionbroker/test/b.xml", ID: id(61), Object: mission},
	})
	want := []Older{{TitleKey: "A_Title", DescKey: "A_Desc", Flags: []string{"Chain", "Unique"}, Difficulty: 3, Cooldown: Cooldown{}, Rep: 200, Haul: true}}
	if !reflect.DeepEqual(d.Older, want) {
		t.Errorf("got %+v", d.Older)
	}
}

func TestReportsMissingFields(t *testing.T) {
	raw := dcbtest.Build([]dcbtest.Struct{{Name: "ContractGenerator"}}, nil)
	d, err := Extract(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(d.Missing) == 0 || d.Missing[0] != "ContractGenerator.generators" {
		t.Errorf("got %v, %v", d, err)
	}
}

func TestRecipe(t *testing.T) {
	stat := func(n int, ranges ...o) o {
		return o{Type: "CraftingCostContext_ResultGameplayPropertyModifiers", Fields: m{"gameplayPropertyModifiers": o{Type: "CraftingGameplayPropertyModifiers_List", Fields: m{
			"gameplayPropertyModifiers": []o{{Type: "CraftingGameplayPropertyModifierCommon", Fields: m{"gameplayPropertyRecord": ref(n), "valueRanges": ranges}}}}}}}
	}
	linear := func(from, to float64) o {
		return o{Type: "CraftingGameplayPropertyModifierValueRange_Linear", Fields: m{"modifierAtStart": from, "modifierAtEnd": to}}
	}
	step := func(add, quality int) o {
		return o{Type: "CraftingGameplayPropertyModifierValueRange_LinearIntegerAdditive", Fields: m{"additiveModifierAtStart": add, "additiveModifierAtEnd": add, "startQuality": quality}}
	}
	part := func(name string, options, context []o) o {
		return o{Type: "CraftingCost_Select", Fields: m{"count": 1, "nameInfo": o{Type: "CraftingNameInfo", Fields: m{"displayName": name}}, "options": options, "context": context}}
	}
	bp := blueprint(10)
	bp.Fields["blueprint"].(o).Fields["tiers"] = []o{{Type: "CraftingBlueprintTier", Fields: m{"recipe": o{Type: "CraftingRecipe", Fields: m{"costs": o{Type: "CraftingRecipeCosts", Fields: m{
		"craftTime": o{Type: "TimeValue_Partitioned", Fields: m{"hours": 1, "minutes": 2, "seconds": 3}},
		"mandatoryCost": o{Type: "CraftingCost_Select", Fields: m{"count": 1, "options": []o{
			part("@slot_A", []o{{Type: "CraftingCost_Resource", Fields: m{"resource": ref(80), "minQuality": 500, "quantity": o{Type: "SStandardCargoUnit", Fields: m{"standardCargoUnits": 0.42}}}}},
				[]o{stat(81, linear(0.9, 1), linear(1, 1.1)), stat(81)}),
			part("@slot_B", []o{{Type: "CraftingCost_Item", Fields: m{"entityClass": ref(10), "quantity": 58}}}, []o{stat(81, step(-1, 0), step(0, 400), step(1, 900))}),
		}}}}}}}}}}
	d := extract(t, []dcbtest.Record{
		{Name: "EntityClassDefinition.gun", ID: id(10), Object: item("@item_NameGun")},
		{Name: "ResourceType.Torite", ID: id(80), Object: o{Type: "ResourceType", Fields: m{"displayName": "@torite"}}},
		{Name: "Stat", ID: id(81), Object: o{Type: "CraftingGameplayPropertyDef", Fields: m{"propertyName": "@stat"}}},
		{Name: "CraftingBlueprintRecord.BP", ID: id(13), Object: bp},
	})
	want := Recipe{Seconds: 3723, Choose: 1, Parts: []Part{
		{"slot_A", []Material{{NameKey: "torite", SCU: 0.42, MinQuality: 500}}, []Effect{{NameKey: "stat", From: 0.9, To: 1.1}}},
		{"slot_B", []Material{{NameKey: "item_NameGun", Count: 58}}, []Effect{{NameKey: "stat", From: -1, To: 1, Add: true, Best: 900}}},
	}}
	if got := d.Blueprints[0].Recipe; !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %+v\nwant %+v", got, want)
	}
}
