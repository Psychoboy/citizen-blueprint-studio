package gamedata

import (
	"math"

	"citizen-blueprint-studio/internal/dcb"
)

// Recipe is what it takes to craft a blueprint's item.
type Recipe struct {
	Seconds int `json:",omitempty"`
	// Choose is set if only that many of the parts are needed.
	Choose int    `json:",omitempty"`
	Parts  []Part `json:",omitempty"`
}

// Part is one slot of a recipe. It takes any one of its materials.
type Part struct {
	NameKey   string
	Materials []Material
	Effects   []Effect `json:",omitempty"`
}

// Material is measured in cargo units (SCU) or in pieces.
type Material struct {
	NameKey    string
	SCU        float64 `json:",omitempty"`
	Count      int     `json:",omitempty"`
	MinQuality int     `json:",omitempty"`
}

// Effect is how a stat changes from the worst quality of the material to the best. It is a
// factor, or a number to add that is at its best from a certain quality on.
type Effect struct {
	NameKey  string
	From, To float64
	Add      bool `json:",omitempty"`
	Best     int  `json:",omitempty"`
}

func recipe(db *dcb.DB, bp dcb.Object) Recipe {
	tiers := bp.Objects("tiers")
	if len(tiers) == 0 {
		return Recipe{}
	}
	costs := tiers[0].Object("recipe").Object("costs")
	time := costs.Object("craftTime")
	out := Recipe{Seconds: int(((time.Number("days")*24+time.Number("hours"))*60+time.Number("minutes"))*60 + time.Number("seconds"))}
	needed := costs.Object("mandatoryCost")
	for _, slot := range needed.Objects("options") {
		p := Part{NameKey: key(slot.Object("nameInfo").Text("displayName"))}
		for _, o := range slot.Objects("options") {
			m := Material{MinQuality: int(o.Number("minQuality"))}
			if r, ok := db.Record(o.Ref("resource")); ok {
				m.NameKey, m.SCU = key(r.Text("displayName")), round(o.Object("quantity").Number("standardCargoUnits"))
			} else if e, ok := db.Record(o.Ref("entityClass")); ok {
				_, m.NameKey = entityItem(e.Object)
				m.Count = int(o.Number("quantity"))
			}
			p.Materials = append(p.Materials, m)
		}
		for _, c := range slot.Objects("context") {
			for _, x := range c.Object("gameplayPropertyModifiers").Objects("gameplayPropertyModifiers") {
				if e, ok := effect(db, x); ok {
					p.Effects = append(p.Effects, e)
				}
			}
		}
		out.Parts = append(out.Parts, p)
	}
	if n := int(needed.Number("count")); n > 0 && n < len(out.Parts) {
		out.Choose = n
	}
	return out
}

func effect(db *dcb.DB, x dcb.Object) (Effect, bool) {
	stat, _ := db.Record(x.Ref("gameplayPropertyRecord"))
	ranges := x.Objects("valueRanges")
	if len(ranges) == 0 {
		return Effect{}, false
	}
	first, last := ranges[0], ranges[len(ranges)-1]
	e := Effect{NameKey: key(stat.Text("propertyName"))}
	switch first.Type() {
	case "CraftingGameplayPropertyModifierValueRange_Linear":
		e.From, e.To = round(first.Number("modifierAtStart")), round(last.Number("modifierAtEnd"))
	case "CraftingGameplayPropertyModifierValueRange_LinearIntegerAdditive":
		e.Add, e.From, e.To = true, first.Number("additiveModifierAtStart"), last.Number("additiveModifierAtEnd")
		if last.Number("additiveModifierAtStart") == e.To {
			e.Best = int(last.Number("startQuality"))
		}
	default:
		return e, false
	}
	return e, e.NameKey != "" && e.From != e.To
}

// round removes what storing the number in 32 bits added.
func round(v float64) float64 { return math.Round(v*1e4) / 1e4 }
