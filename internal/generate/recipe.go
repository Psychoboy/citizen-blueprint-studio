package generate

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"citizen-blueprint-studio/internal/gamedata"
)

// Recipe is what it takes to craft an item, ready to show.
type Recipe struct {
	Time string `json:"time"`
	// Choose is set if only that many of the parts are needed.
	Choose int    `json:"choose"`
	Parts  []Part `json:"parts"`
}

type Part struct {
	Name      string `json:"name"`
	Materials string `json:"materials"`
	Effects   string `json:"effects"`
}

// Recipe returns how to craft one blueprint. It has no parts if the game does not say.
func (in Input) Recipe(tag string) Recipe {
	g := generator{Input: in}
	out := Recipe{Parts: []Part{}}
	i := slices.IndexFunc(in.Data.Blueprints, func(b gamedata.Blueprint) bool { return b.Tag == tag })
	if i < 0 {
		return out
	}
	r := in.Data.Blueprints[i].Recipe
	out.Time, out.Choose = seconds(r.Seconds), r.Choose
	for _, p := range r.Parts {
		var materials, effects []string
		for _, m := range p.Materials {
			materials = append(materials, amount(m)+" "+g.material(m))
		}
		for _, e := range p.Effects {
			effects = append(effects, g.effect(e))
		}
		name := plain(g.text(p.NameKey))
		if name == "" || strings.Contains(name, "PLACEHOLDER") {
			name = "Part"
		}
		out.Parts = append(out.Parts, Part{name, strings.Join(materials, " or "), strings.Join(effects, ", ")})
	}
	return out
}

func (g *generator) material(m gamedata.Material) string {
	if name := plain(g.text(m.NameKey)); name != "" {
		return name
	}
	return "Unknown material"
}

// materials names everything a recipe can use.
func (g *generator) materials(r gamedata.Recipe) []string {
	var out []string
	for _, p := range r.Parts {
		for _, m := range p.Materials {
			out = append(out, g.material(m))
		}
	}
	return distinct(out)
}

func amount(m gamedata.Material) string {
	text := strconv.Itoa(m.Count) + "x"
	if m.SCU > 0 {
		text = strconv.FormatFloat(m.SCU, 'f', -1, 64) + " SCU"
	}
	if m.MinQuality > 1 {
		text += fmt.Sprintf(" (quality %d or better)", m.MinQuality)
	}
	return text
}

func (g *generator) effect(e gamedata.Effect) string {
	name := plain(g.text(e.NameKey))
	if e.Add {
		text := fmt.Sprintf("%s %+g to %+g", name, e.From, e.To)
		if e.Best > 0 {
			text += fmt.Sprintf(" (best from quality %d)", e.Best)
		}
		return text
	}
	percent := func(v float64) string { return strconv.FormatFloat((v-1)*100, 'f', 1, 64) }
	show := func(v float64) string {
		text := strings.TrimSuffix(percent(v), ".0")
		if v > 1 {
			text = "+" + text
		}
		return text + "%"
	}
	return name + " " + show(e.From) + " to " + show(e.To)
}

func seconds(n int) string {
	if n <= 0 {
		return ""
	}
	var out []string
	if n >= 60 {
		out = append(out, duration(n/60))
	}
	if n%60 > 0 {
		out = append(out, fmt.Sprintf("%d s", n%60))
	}
	return strings.Join(out, " ")
}
