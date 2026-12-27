package server

import (
	"cmp"
	"slices"
	"strings"

	"citizen-blueprint-studio/internal/gamedata"
	"citizen-blueprint-studio/internal/generate"
)

type missionRow struct {
	Title      string `json:"title"`
	From       string `json:"from"`
	Type       string `json:"type"`
	Where      string `json:"where"`
	Rep        int    `json:"rep"`
	Blueprints int    `json:"blueprints"`
	Missing    int    `json:"missing"`
	Items      string `json:"items"`
}

type missionPage struct {
	Total int          `json:"total"`
	Rows  []missionRow `json:"rows"`
}

// missionFilter is what the page asks for. An empty field lets everything through.
type missionFilter struct{ text, rewards, giver, kind, system, sort string }

func (o *opened) searchMissions(f missionFilter, offset int) missionPage {
	// A complete title means that mission only, as links from other pages use.
	exact := slices.ContainsFunc(o.missions, func(m generate.Mission) bool { return m.Title == f.text })
	has := func(list []string, picked string) bool { return picked == "" || slices.Contains(list, picked) }
	var found []missionRow
	for _, m := range o.missions {
		if exact && m.Title != f.text || !exact && !hasWords(m.Title+" "+strings.Join(m.Givers, " ")+" "+strings.Join(m.Items, " "), f.text) ||
			!has(m.Givers, f.giver) || !has(m.Types, f.kind) || !has(m.Systems, f.system) {
			continue
		}
		row := missionRow{Title: m.Title, From: strings.Join(m.Givers, ", "), Type: strings.Join(m.Types, ", "), Where: strings.Join(m.Systems, ", "), Rep: m.Rep, Blueprints: len(m.Blueprints), Items: strings.Join(m.Items, ", ")}
		for _, tag := range m.Blueprints {
			if !o.owned[tag] {
				row.Missing++
			}
		}
		if f.rewards == "any" && row.Blueprints == 0 || f.rewards == "missing" && row.Missing == 0 || f.rewards == "items" && row.Items == "" {
			continue
		}
		found = append(found, row)
	}
	switch f.sort {
	case "missing":
		slices.SortStableFunc(found, func(a, b missionRow) int { return cmp.Compare(b.Missing, a.Missing) })
	case "rep":
		slices.SortStableFunc(found, func(a, b missionRow) int { return cmp.Compare(b.Rep, a.Rep) })
	}
	from := min(offset, len(found))
	return missionPage{len(found), append([]missionRow{}, found[from:min(from+pageSize, len(found))]...)}
}

type missionChoices struct {
	Givers  []string `json:"givers"`
	Types   []string `json:"types"`
	Systems []string `json:"systems"`
}

func (o *opened) missionChoices() missionChoices {
	pick := func(names func(generate.Mission) []string, last string) []string {
		set := map[string]bool{}
		for _, m := range o.missions {
			for _, name := range names(m) {
				set[name] = true
			}
		}
		return sorted(set, last)
	}
	return missionChoices{
		pick(func(m generate.Mission) []string { return m.Givers }, generate.UnknownGiver),
		pick(func(m generate.Mission) []string { return m.Types }, generate.OtherType),
		pick(func(m generate.Mission) []string { return m.Systems }, ""),
	}
}

type missionDetails struct {
	generate.Source
	Text       string         `json:"text"`
	Blueprints []blueprintRow `json:"blueprints"`
}

func (o *opened) missionDetails(data *gamedata.Data, title string) missionDetails {
	source, text, places := generate.Input{Language: o.Stock, Data: data, Owned: o.owned}.Mission(title)
	out := missionDetails{source, text, []blueprintRow{}}
	for _, b := range o.blueprints {
		if slices.Contains(b.Missions, title) {
			row := o.row(b)
			row.Where = places[b.Tag]
			out.Blueprints = append(out.Blueprints, row)
		}
	}
	return out
}
