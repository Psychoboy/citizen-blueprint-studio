// Package generate writes the item tags and mission info that go into the game's text.
package generate

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

type Group struct {
	On     bool   `json:"on"`
	Format string `json:"format"`
}

type Tags struct {
	Components Group `json:"components"`
	Weapons    Group `json:"weapons"`
	Missiles   Group `json:"missiles"`
	// Labels are the short forms used in tags, by the word they stand for.
	Labels map[string]string `json:"labels"`
}

func DefaultTags() Tags {
	return Tags{
		Components: Group{true, "{name} [{class}-{size}-{grade}]"},
		Weapons:    Group{true, "{name} [{damage}-{size}]"},
		Missiles:   Group{true, "{name} [{tracking}-{size}]"},
		Labels: map[string]string{
			"Military": "MIL", "Civilian": "CIV", "Competition": "CMP", "Industrial": "IND", "Stealth": "STH",
			"Physical": "P", "Energy": "E", "Distortion": "D",
			"Infrared": "IR", "Electromagnetic": "EM", "Cross Section": "CS", "Bomb": "B", "Bomb Rack": "BRK", "Rocket Pod": "RKT",
		},
	}
}

const maxFormat = 100

var (
	part       = regexp.MustCompile(`\{[^{}]*\}`)
	groupParts = map[string][]string{
		"components": {"{name}", "{class}", "{size}", "{grade}"},
		"weapons":    {"{name}", "{damage}", "{size}"},
		"missiles":   {"{name}", "{tracking}", "{size}"},
	}
)

func (t *Tags) Validate() error {
	labels := DefaultTags().Labels
	for word := range labels {
		if v := strings.TrimSpace(t.Labels[word]); v != "" {
			if len(v) > 20 || strings.ContainsAny(v, "\r\n\\<>{}~") {
				return fmt.Errorf("the label for %s has characters the game cannot show, or is too long", word)
			}
			labels[word] = v
		}
	}
	t.Labels = labels
	defaults := DefaultTags()
	for name, pair := range map[string][2]*Group{
		"components": {&t.Components, &defaults.Components}, "weapons": {&t.Weapons, &defaults.Weapons}, "missiles": {&t.Missiles, &defaults.Missiles},
	} {
		g := pair[0]
		if g.Format = strings.TrimSpace(g.Format); g.Format == "" {
			g.Format = pair[1].Format
		}
		if len(g.Format) > maxFormat || strings.ContainsAny(g.Format, "\r\n\x00") {
			return fmt.Errorf("the format for %s is too long", name)
		}
		if !strings.Contains(g.Format, "{name}") {
			return fmt.Errorf("the format for %s needs {name}", name)
		}
		for _, p := range part.FindAllString(g.Format, -1) {
			if !slices.Contains(groupParts[name], p) {
				return fmt.Errorf("the format for %s can use %s, not %s", name, strings.Join(groupParts[name], " "), p)
			}
		}
		if strings.ContainsAny(part.ReplaceAllString(g.Format, ""), "{}") {
			return errors.New("a { or } in the format has no partner")
		}
	}
	return nil
}

// Text is a language file by lower case key.
type Text func(fold string) (string, bool)

type details struct {
	group string
	parts map[string]string
}

var (
	detail  = regexp.MustCompile(`(?i)(?:^|\\n)\s*(Size|Grade|Class|Tracking Signal|Item Type)\s*:\s*([^\\]+)`)
	keySize = regexp.MustCompile(`_s0*(\d+)`)
	number  = regexp.MustCompile(`^S?0*(\d+)`)
)

// apply adds the tag to one item, or returns name unchanged when a detail is unknown.
func (t Tags) apply(name string, d details) string {
	g := map[string]Group{"components": t.Components, "weapons": t.Weapons, "missiles": t.Missiles}[d.group]
	if !g.On || strings.TrimSpace(name) == "" {
		return name
	}
	complete := true
	out := part.ReplaceAllStringFunc(g.Format, func(p string) string {
		if p == "{name}" {
			return strings.TrimSpace(name)
		}
		v := d.parts[p]
		if label, ok := t.Labels[v]; ok {
			v = label
		}
		complete = complete && v != ""
		return v
	})
	if !complete {
		return name
	}
	return out
}

// describe reads an item's details from its English description, and from its key
// when the description leaves them out.
func describe(fold string, english Text) (details, bool) {
	base := strings.TrimSuffix(fold, "_short")
	found := map[string]string{}
	for _, k := range slices.Compact([]string{base, fold, strings.TrimSuffix(base, "_scitem"), base + "_scitem"}) {
		rest := strings.TrimPrefix(strings.TrimPrefix(k, "item_name"), "_")
		for _, dk := range [...]string{"item_desc_" + rest, "item_desc" + rest} {
			v, ok := english(dk)
			if !ok || len(found) > 0 {
				continue
			}
			for _, m := range detail.FindAllStringSubmatch(v, -1) {
				if name := strings.ToLower(m[1]); found[name] == "" {
					found[name] = strings.TrimSpace(m[2])
				}
			}
		}
	}
	size := ""
	if m := number.FindStringSubmatch(found["size"]); m != nil {
		size = "S" + m[1]
	} else if m := keySize.FindStringSubmatch(base); m != nil {
		size = "S" + m[1]
	}
	d := details{parts: map[string]string{"{size}": size}}
	kind := strings.ToLower(found["item type"])
	switch {
	case missile(base, kind, found["tracking signal"], &d):
	case class(found["class"]) != "" && found["grade"] != "" && found["grade"] != "N/A":
		d.group = "components"
		d.parts["{class}"] = class(found["class"])
		if d.parts["{grade}"] = found["grade"]; strings.EqualFold(found["grade"], "Bespoke") {
			d.parts["{grade}"] = "B"
		}
	case damage(kind) != "" && found["size"] != "" && size != "S0":
		d.group = "weapons"
		d.parts["{damage}"] = damage(kind)
	default:
		return d, false
	}
	return d, true
}

func class(v string) string {
	for _, c := range [...]string{"Military", "Civilian", "Competition", "Industrial", "Stealth"} {
		if strings.EqualFold(v, c) {
			return c
		}
	}
	return ""
}

func missile(fold, kind, signal string, d *details) bool {
	signal = strings.ToLower(strings.ReplaceAll(signal, " ", ""))
	if signal == "infared" {
		signal = "infrared"
	}
	for _, s := range [...]struct{ word, key, name string }{
		{"infra", "_ir_", "Infrared"}, {"electro", "_em_", "Electromagnetic"}, {"cross", "_cs_", "Cross Section"},
	} {
		if strings.HasPrefix(signal, s.word) || signal == "" && kind == "" && strings.Contains(fold, "misl_") && strings.Contains(fold, s.key) {
			d.group, d.parts["{tracking}"] = "missiles", s.name
			return true
		}
	}
	switch {
	case kind == "bomb rack":
		d.parts["{tracking}"] = "Bomb Rack"
	case kind == "rocket pod":
		d.parts["{tracking}"] = "Rocket Pod"
	case strings.Contains(fold, "bomb_s"):
		d.parts["{tracking}"] = "Bomb"
	default:
		return false
	}
	d.group = "missiles"
	return true
}

func damage(kind string) string {
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(kind, w) })
	}
	switch {
	case has("mining"):
		return ""
	case has("distortion"):
		return "Distortion"
	case has("laser", "neutron", "plasma", "tachyon", "electron", "energy"):
		return "Energy"
	case has("ballistic", "gatling", "scattergun", "mass driver"):
		return "Physical"
	}
	return ""
}

// items returns the details of every item name in the game that can carry a tag.
func items(names []string, english Text) map[string]details {
	out := map[string]details{}
	for _, fold := range names {
		if d, ok := describe(fold, english); ok {
			out[fold] = d
		}
	}
	return out
}

// Example is one real item for the live preview on the settings page.
type Example struct {
	Group string `json:"group"`
	Text  string `json:"text"`
}

func (g *generator) examples() []Example {
	const each = 3
	seen := map[string]int{}
	out := []Example{}
	for _, fold := range slices.Sorted(maps.Keys(g.items)) {
		text, ok := g.out[fold]
		if group := g.items[fold].group; ok && seen[group] < each && !strings.HasSuffix(fold, "_short") {
			seen[group]++
			out = append(out, Example{group, text})
		}
	}
	return out
}

// IsItemName reports whether a lower case key names an item.
func IsItemName(fold string) bool { return strings.HasPrefix(fold, "item_name") }
