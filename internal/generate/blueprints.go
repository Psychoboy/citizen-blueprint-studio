package generate

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"citizen-blueprint-studio/internal/gamedata"
	"citizen-blueprint-studio/internal/ini"
)

// Blueprint is a craftable item with its name in the game's language and in English.
type Blueprint struct {
	Tag     string
	Name    string
	English string
	Type    string
	Maker   string
	// Missions are the titles of the missions that can give it.
	Missions []string
	// Materials are the names of everything its recipe can use.
	Materials []string
}

// Shown for blueprints the game gives no type or manufacturer.
const (
	OtherType    = "Other"
	UnknownMaker = "Unknown"
)

// types names the game's item types. A type with its sub type wins over the type alone.
var types = map[string]string{
	"Char_Armor_Arms":           "Armor arms",
	"Char_Armor_Backpack":       "Backpack",
	"Char_Armor_Helmet":         "Armor helmet",
	"Char_Armor_Legs":           "Armor legs",
	"Char_Armor_Torso":          "Armor core",
	"Char_Armor_Undersuit":      "Undersuit",
	"Char_Clothing_Feet":        "Clothing",
	"Char_Clothing_Hands":       "Clothing",
	"Char_Clothing_Hat":         "Clothing",
	"Char_Clothing_Legs":        "Clothing",
	"Char_Clothing_Torso_0":     "Clothing",
	"Char_Clothing_Torso_1":     "Clothing",
	"Cooler":                    "Cooler",
	"DockingCollar":             "Refueling nozzle",
	"Gadget":                    "Gadget",
	"MiningModifier":            "Mining module",
	"PowerPlant":                "Power plant",
	"QuantumDrive":              "Quantum drive",
	"Radar":                     "Radar",
	"SalvageHead":               "Salvage",
	"SalvageModifier":           "Salvage",
	"Shield":                    "Shield",
	"TractorBeam":               "Tractor beam",
	"WeaponAttachment":          "FPS attachment",
	"WeaponAttachment.Magazine": "FPS ammo",
	"WeaponGun":                 "Ship weapon",
	"WeaponMining":              "Mining laser",
	"WeaponPersonal":            "FPS weapon",
}

var (
	manufacturer = regexp.MustCompile(`(?i)(?:^|\\n)\s*Manufacturer\s*:\s*([^\\]+)`)
	markup       = regexp.MustCompile(`</?EM\d*>`)
	filledIn     = regexp.MustCompile(`~mission\(([^)]*)\)`)
	wordBreak    = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

func (g *generator) blueprints(missions []Mission) []Blueprint {
	from := map[string][]string{}
	for _, m := range missions {
		for _, tag := range m.Blueprints {
			from[tag] = append(from[tag], m.Title)
		}
	}
	var out []Blueprint
	for _, bp := range g.Data.Blueprints {
		english, _ := g.English(ini.Fold(bp.NameKey))
		if english == "" {
			continue
		}
		kind, _, _ := strings.Cut(bp.Kind, ".")
		out = append(out, Blueprint{bp.Tag, g.blueprintName(bp), english, cmp.Or(types[bp.Kind], types[kind], OtherType), g.maker(bp), from[bp.Tag], g.materials(bp.Recipe)})
	}
	slices.SortFunc(out, func(a, b Blueprint) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Tag, b.Tag))
	})
	return out
}

// maker falls back to the item's description, because the game leaves some manufacturers empty.
func (g *generator) maker(bp gamedata.Blueprint) string {
	desc, _ := g.English(strings.Replace(ini.Fold(bp.NameKey), "item_name", "item_desc", 1))
	written := ""
	if m := manufacturer.FindStringSubmatch(desc); m != nil {
		written = m[1]
	}
	for _, v := range [...]string{g.text(bp.MakerKey), written} {
		if v = strings.TrimSpace(v); v != "" && !strings.Contains(v, "PLACEHOLDER") {
			return v
		}
	}
	return UnknownMaker
}

// missionTitle makes a title readable where the game fills in a part later. A title that is
// filled in completely is named after what goes there.
func missionTitle(v string) string {
	v = plain(v)
	if m := filledIn.FindStringSubmatch(v); m != nil && m[0] == v {
		name := strings.ReplaceAll(m[1][strings.LastIndexByte(m[1], '|')+1:], "Title", "")
		return wordBreak.ReplaceAllString(name, "$1 $2")
	}
	return strings.TrimSpace(filledIn.ReplaceAllString(v, "..."))
}

// poolRank reads the reputation rank from the name of a blueprint pool, as "Rank 1-3".
func poolRank(name string) string {
	m := rankRange.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	if m[2] != "" {
		return "Rank " + m[1] + "-" + m[2]
	}
	return "Rank " + m[1]
}
