// Package gamedata picks the mission and blueprint facts out of the game database.
package gamedata

import (
	"cmp"
	"io"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"citizen-blueprint-studio/internal/dcb"
)

// Format changes whenever the stored facts change, so older caches are read again.
const Format = 5

// Text fields ending in Key hold localization keys, not text.
type Data struct {
	Format     int
	Blueprints []Blueprint
	Pools      map[string]Pool
	Contracts  []Contract
	Older      []Older
	// Missing lists database fields this version of the app expected but did not find.
	Missing []string
}

type Blueprint struct {
	Tag     string
	NameKey string
	// Kind is the game's item type and sub type, like "Char_Armor_Torso.Heavy".
	Kind     string
	MakerKey string
	Recipe   Recipe
}

type Pool struct {
	Name string
	// Items are indexes into Data.Blueprints.
	Items []int
}

type Cooldown struct{ Personal, Abandoned int }

type Contract struct {
	TitleKey   string
	DescKey    string
	Name       string
	Place      string
	Flags      []string
	Difficulty [4]int
	Cooldown   Cooldown
	Rep        int
	Penalty    int
	RankKey    string
	Rewards    []Reward
	GiverKey   string
	KindKey    string
	// Systems are the star systems it is offered in, if the game says so.
	Systems []string
	Illegal bool
	// Alone missions cannot be shared with other players.
	Alone bool
	// Fee is paid to start, and Minutes is how long the game expects it to take.
	Fee     int
	Minutes int
	Items   []Item
}

// Item is a reward other than a blueprint.
type Item struct {
	NameKey string
	Amount  int
}

type Reward struct {
	Pool   string
	Chance float64
}

// Older is a mission from the system the game used before contracts.
type Older struct {
	TitleKey   string
	DescKey    string
	Flags      []string
	Difficulty int
	Cooldown   Cooldown
	Rep        int
	Haul       bool
}

func Extract(r io.ReaderAt, size int64) (*Data, error) {
	db, err := dcb.Open(r, size)
	if err != nil {
		return nil, err
	}
	d := &Data{Format: Format, Pools: map[string]Pool{}, Missing: missing(db)}
	d.blueprints(db)
	d.contracts(db)
	d.older(db)
	return d, db.Err()
}

func missing(db *dcb.DB) []string {
	return slices.Concat(
		db.Missing("ContractGenerator", "generators"),
		db.Missing("ContractGeneratorHandler_Career", "contracts", "notForRelease", "debugName", "defaultAvailability", "contractParams"),
		db.Missing("CareerContract", "notForRelease", "debugName", "template", "paramOverrides", "subContracts", "contractResults", "minStanding"),
		db.Missing("ContractParamOverrides", "stringParamOverrides", "boolParamOverrides", "intParamOverrides"),
		db.Missing("ContractStringParam", "param", "value"),
		db.Missing("ContractAvailability", "onceOnly", "hasPersonalCooldown", "personalCooldownTime", "abandonedCooldownTime"),
		db.Missing("ContractResults", "contractResults", "difficulty", "contractBuyInAmount", "timeToComplete"),
		db.Missing("ContractDisplayInfo", "illegal", "type"),
		db.Missing("MissionType", "LocalisedTypeName"),
		db.Missing("ContractResult_Item", "entityClass", "amount"),
		db.Missing("ContractResult_ItemsWeighting", "itemAwardStructure"),
		db.Missing("ItemAwardWeightings", "awards"),
		db.Missing("ItemAwardEntityClass", "entityClass", "amountToAward"),
		db.Missing("ActiveContractSettings", "canBeShared"),
		db.Missing("ContractDifficulty", "mechanicalSkill", "mentalLoad", "riskOfLoss", "gameKnowledge"),
		db.Missing("ContractResult_LegacyReputation", "contractResultReputationAmounts"),
		db.Missing("SReputationRewardAmount", "reputationAmount"),
		db.Missing("BlueprintRewards", "chance", "blueprintPool"),
		db.Missing("BlueprintPoolRecord", "blueprintRewards"),
		db.Missing("CraftingBlueprintRecord", "blueprint"),
		db.Missing("CraftingBlueprint", "tiers"),
		db.Missing("CraftingRecipeCosts", "craftTime", "mandatoryCost"),
		db.Missing("CraftingCost_Select", "options", "count", "nameInfo", "context"),
		db.Missing("CraftingCost_Resource", "resource", "quantity", "minQuality"),
		db.Missing("CraftingCost_Item", "entityClass", "quantity", "minQuality"),
		db.Missing("CraftingGameplayPropertyModifierCommon", "gameplayPropertyRecord", "valueRanges"),
		db.Missing("SItemDefinition", "Type", "SubType", "Manufacturer"),
		db.Missing("SCItemManufacturer", "Localization"),
		db.Missing("MissionBrokerEntry", "title", "description", "missionDifficulty", "missionResultReputationRewards"),
	)
}

// key turns a "@name" reference into a localization key. The game uses LOC_ keys as "not set".
func key(ref string) string {
	k, ok := strings.CutPrefix(ref, "@")
	if !ok || strings.HasPrefix(k, "LOC_") {
		return ""
	}
	return k
}

func shortName(record string) string {
	return record[strings.LastIndexByte(record, '.')+1:]
}

func (d *Data) blueprints(db *dcb.DB) {
	entities := map[string]dcb.Record{}
	db.Records("EntityClassDefinition", func(r dcb.Record) { entities[strings.ToLower(shortName(r.Name))] = r })
	index := map[string]int{}
	db.Records("CraftingBlueprintRecord", func(r dcb.Record) {
		bp := r.Object.Object("blueprint")
		tag := shortName(r.Name)
		var item dcb.Object
		name := ""
		if e, ok := db.Record(bp.Object("processSpecificData").Ref("entityClass")); ok {
			item, name = entityItem(e.Object)
		}
		if name == "" {
			// Some blueprints point at an item that does not exist yet, but share its name.
			item, name = entityItem(entities[strings.TrimPrefix(strings.ToLower(tag), "bp_craft_")].Object)
		}
		if name == "" {
			name = key(bp.Text("blueprintName"))
		}
		maker, _ := db.Record(item.Ref("Manufacturer"))
		index[r.ID] = len(d.Blueprints)
		d.Blueprints = append(d.Blueprints, Blueprint{tag, name, strings.Trim(item.Text("Type")+"."+item.Text("SubType"), "."),
			key(maker.Object.Object("Localization").Text("Name")), recipe(db, bp)})
	})
	db.Records("BlueprintPoolRecord", func(r dcb.Record) {
		p := Pool{Name: shortName(r.Name)}
		for _, x := range r.Objects("blueprintRewards") {
			if i, ok := index[x.Ref("blueprintRecord")]; ok {
				p.Items = append(p.Items, i)
			}
		}
		if len(p.Items) > 0 {
			d.Pools[r.ID] = p
		}
	})
}

// entityItem returns the item definition of an entity and the key of its name.
func entityItem(e dcb.Object) (dcb.Object, string) {
	for _, c := range e.Objects("Components") {
		def := c.Object("AttachDef")
		if k := key(def.Object("Localization").Text("Name")); k != "" {
			return def, k
		}
	}
	return dcb.Object{}, ""
}

func (d *Data) contracts(db *dcb.DB) {
	db.Records("ContractGenerator", func(r dcb.Record) {
		for _, h := range r.Objects("generators") {
			if t := h.Type(); t != "ContractGeneratorHandler_Career" && t != "ContractGeneratorHandler_List" || h.Bool("notForRelease") {
				continue
			}
			for _, c := range h.Objects("contracts") {
				if !c.Bool("notForRelease") {
					d.contract(db, h, c)
				}
			}
		}
	})
}

func (d *Data) contract(db *dcb.DB, h, c dcb.Object) {
	own := c.Object("paramOverrides")
	out := Contract{Name: c.Text("debugName"), Cooldown: cooldown(h.Object("defaultAvailability"), own)}
	out.Place = place(out.Name)
	if out.Place == "" {
		out.Place = place(h.Text("debugName"))
	}
	if h.Object("defaultAvailability").Bool("onceOnly") {
		out.Flags = append(out.Flags, "Unique")
	}
	if chained(h) {
		out.Flags = append(out.Flags, "Chain")
	}
	if strings.Contains(strings.ToLower(out.Name), "intro") {
		out.Flags = append(out.Flags, "Starter")
	}
	if rank, ok := db.Record(c.Ref("minStanding")); ok {
		out.RankKey = key(rank.Text("displayName"))
	}
	results := c.Object("contractResults")
	diff := results.Object("difficulty")
	for i, name := range [...]string{"mechanicalSkill", "mentalLoad", "riskOfLoss", "gameKnowledge"} {
		out.Difficulty[i] = rating(diff.Text(name))
	}
	out.Fee, out.Minutes = int(results.Number("contractBuyInAmount")), minutes(results.Number("timeToComplete"))
	d.offer(db, h, c, &out)
	other := 0
	for _, x := range results.Objects("contractResults") {
		switch x.Type() {
		case "BlueprintRewards":
			if _, ok := d.Pools[x.Ref("blueprintPool")]; ok {
				out.Rewards = append(out.Rewards, Reward{x.Ref("blueprintPool"), x.Number("chance")})
			}
		case "ContractResult_LegacyReputation":
			// A contract can also pay the faction's guild. The mission giver's own reward is the one shown.
			to := x.Object("contractResultReputationAmounts")
			amount := reputation(db, to)
			if amount > 0 && to.Ref("factionReputation") != h.Ref("factionReputation") {
				other = cmp.Or(other, amount)
			} else if amount > 0 && out.Rep == 0 {
				out.Rep = amount
			} else if amount < 0 && out.Penalty == 0 {
				out.Penalty = amount
			}
		case "ContractResult_Item":
			out.addItem(db, x.Ref("entityClass"), x.Number("amount"))
		case "ContractResult_ItemsWeighting":
			// The game can pick from several sets by weight, but so far there is always one.
			for _, set := range x.Objects("itemAwardStructure") {
				for _, a := range set.Objects("awards") {
					out.addItem(db, a.Ref("entityClass"), a.Number("amountToAward"))
				}
			}
		case "ContractResult_ScenarioProgress":
			if out.Rep == 0 {
				out.Rep = max(0, int(x.Number("PointsToAward")))
			}
		}
	}

	out.Rep = cmp.Or(out.Rep, other)

	title, desc := texts(own)
	if title == "" || desc == "" {
		if tpl, ok := db.Record(c.Ref("template")); ok {
			t, ds := templateTexts(tpl.Object)
			title, desc = cmp.Or(title, t), cmp.Or(desc, ds)
		}
	}
	if title != "" {
		out.TitleKey, out.DescKey = title, desc
		d.Contracts = append(d.Contracts, out)
	}
	for _, sub := range c.Objects("subContracts") {
		if t, ds := texts(sub); t != "" {
			out.TitleKey, out.DescKey = t, cmp.Or(ds, desc)
			d.Contracts = append(d.Contracts, out)
		}
	}
}

func (c *Contract) addItem(db *dcb.DB, entity string, amount float64) {
	if e, ok := db.Record(entity); ok {
		if _, name := entityItem(e.Object); name != "" {
			c.Items = append(c.Items, Item{name, max(1, int(amount))})
		}
	}
}

// offer reads who gives the mission, what it is and where. The contract's own values go before
// those of its group, and those before the template's.
func (d *Data) offer(db *dcb.DB, h, c dcb.Object, out *Contract) {
	tpl, _ := db.Record(c.Ref("template"))
	info := tpl.Object.Object("contractDisplayInfo")
	kind := info.Ref("type")
	out.Illegal = info.Bool("illegal")
	out.Alone = tpl.Object.OK() && !tpl.Object.Object("contractClass").Object("additionalParams").Bool("canBeShared")
	for _, params := range []dcb.Object{h.Object("contractParams"), c.Object("paramOverrides")} {
		for _, p := range params.Objects("stringParamOverrides") {
			if p.Text("param") == "Contractor" {
				out.GiverKey = cmp.Or(key(p.Text("value")), out.GiverKey)
			}
		}
		for _, p := range params.Objects("boolParamOverrides") {
			switch p.Text("param") {
			case "Illegal":
				out.Illegal = p.Bool("value")
			case "CanBeShared":
				out.Alone = !p.Bool("value")
			}
		}
		if own := params.Ref("missionTypeOverride"); own != "" {
			if _, ok := db.Record(own); ok {
				kind = own
			}
		}
	}
	if r, ok := db.Record(kind); ok {
		out.KindKey = key(r.Text("LocalisedTypeName"))
	}
	for _, p := range slices.Concat(h.Object("defaultAvailability").Objects("prerequisites"), c.Objects("additionalPrerequisites")) {
		if r, ok := db.Record(cmp.Or(p.Ref("localityAvailable"), p.Ref("locationAvailable"))); ok {
			out.Systems = addSystems(out.Systems, shortName(r.Name))
		}
	}
	if len(out.Systems) == 0 {
		out.Systems = addSystems(nil, out.Place)
	}
}

// starSystems finds the systems in internal place names, such as Stanton1, RegionB and RR_P3_L1.
var starSystems = []struct {
	name string
	in   *regexp.Regexp
}{
	{"Nyx", regexp.MustCompile("Nyx")},
	{"Pyro", regexp.MustCompile("Pyro|Region ?[A-D]|^RR_P[0-9]")},
	{"Stanton", regexp.MustCompile("Stanton|ArcCorp|Crusader")},
}

func addSystems(list []string, place string) []string {
	for _, s := range starSystems {
		if s.in.MatchString(place) && !slices.Contains(list, s.name) {
			list = append(list, s.name)
		}
	}
	return list
}

func texts(params dcb.Object) (title, desc string) {
	for _, p := range params.Objects("stringParamOverrides") {
		switch p.Text("param") {
		case "Title":
			title = cmp.Or(title, key(p.Text("value")))
		case "Description":
			desc = cmp.Or(desc, key(p.Text("value")))
		}
	}
	return title, desc
}

func templateTexts(tpl dcb.Object) (title, desc string) {
	for _, v := range tpl.Object("contractDisplayInfo").Texts("displayString") {
		k := key(v)
		if low := strings.ToLower(k); strings.Contains(low, "_title") {
			title = cmp.Or(title, k)
		} else if strings.Contains(low, "_desc") {
			desc = cmp.Or(desc, k)
		}
	}
	return title, desc
}

func chained(h dcb.Object) bool {
	needs := func(list []dcb.Object) bool {
		return slices.ContainsFunc(list, func(p dcb.Object) bool { return p.Type() == "ContractPrerequisite_CompletedContractTags" })
	}
	return needs(h.Object("defaultAvailability").Objects("prerequisites")) ||
		slices.ContainsFunc(h.Objects("contracts"), func(c dcb.Object) bool { return needs(c.Objects("additionalPrerequisites")) })
}

func minutes(v float64) int { return max(0, int(math.Round(v))) }

func cooldown(from, overrides dcb.Object) Cooldown {
	has := from.Bool("hasPersonalCooldown")
	out := Cooldown{minutes(from.Number("personalCooldownTime")), minutes(from.Number("abandonedCooldownTime"))}
	for _, p := range overrides.Objects("boolParamOverrides") {
		if p.Text("param") == "HasPersonalCooldown" {
			has = p.Bool("value")
		}
	}
	for _, p := range overrides.Objects("intParamOverrides") {
		switch p.Text("param") {
		case "PersonalCooldownTime":
			out.Personal = minutes(p.Number("value"))
		case "AbandonedCooldownTime":
			out.Abandoned = minutes(p.Number("value"))
		}
	}
	if !has {
		out.Personal = 0
	}
	return out
}

func reputation(db *dcb.DB, amount dcb.Object) int {
	r, _ := db.Record(amount.Ref("reward"))
	return int(r.Number("reputationAmount"))
}

// rating reads the number at the end of values like Hard_PvE_5.
func rating(v string) int {
	n, err := strconv.Atoi(v[strings.LastIndexByte(v, '_')+1:])
	if err != nil {
		return 0
	}
	return n
}

var (
	systems = []string{"Stanton", "Pyro", "Nyx", "Desert", "ArcCorp", "Crusader"}
	region  = regexp.MustCompile(`^Region([A-Z][0-9]*)$`)
)

// place reads the star system, and its region, out of names like X_Pyro_RegionB_Easy.
func place(name string) string {
	system, area := "", ""
	for _, word := range strings.Split(name, "_") {
		if !slices.ContainsFunc(strings.Split(word, "/"), func(s string) bool { return !slices.Contains(systems, s) }) {
			system, area = word, ""
		} else if m := region.FindStringSubmatch(word); system != "" && m != nil {
			area = m[1]
		}
	}
	if area != "" {
		return system + " Region " + area
	}
	return system
}

func (d *Data) older(db *dcb.DB) {
	db.Records("MissionBrokerEntry", func(r dcb.Record) {
		_, file, ok := strings.Cut(strings.ToLower(path.Clean(strings.ReplaceAll(r.File(), `\`, "/"))), "pu_missions/")
		out := Older{TitleKey: key(r.Text("title")), DescKey: key(r.Text("description")), Difficulty: int(r.Number("missionDifficulty")), Cooldown: cooldown(r.Object, dcb.Object{})}
		if !ok || out.TitleKey == "" && out.DescKey == "" {
			return
		}
		if r.Ref("linkedMission") != "" {
			out.Flags = append(out.Flags, "Chain")
		}
		if r.Bool("tutorial") {
			out.Flags = append(out.Flags, "Starter")
		}
		if r.Bool("onceOnly") {
			out.Flags = append(out.Flags, "Unique")
		}
		out.Haul = strings.HasPrefix(file, "cargo/") || strings.HasPrefix(file, "delivery/")
		if lists := r.Objects("missionResultReputationRewards"); len(lists) > 0 {
			// Only the first faction's reward counts; the rest are bonuses for others.
			scope := ""
			for i, a := range lists[0].Objects("reputationAmounts") {
				if i == 0 {
					scope = a.Ref("reputationScope")
				}
				if a.Ref("reputationScope") == scope {
					out.Rep += reputation(db, a)
				}
			}
		}
		d.Older = append(d.Older, out)
	})
}
