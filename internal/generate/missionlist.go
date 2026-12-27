package generate

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"citizen-blueprint-studio/internal/gamedata"
)

// Mission is every version of a mission that shares one title.
type Mission struct {
	Title   string
	Givers  []string
	Types   []string
	Systems []string
	// Rep is the highest reputation reward.
	Rep int
	// Blueprints are the tags of those it can give.
	Blueprints []string
	// Items are the names of its other rewards.
	Items []string
}

// Source is what is known about a mission, or about its versions that give one blueprint.
type Source struct {
	Title   string   `json:"title"`
	Details []string `json:"details"`
}

const (
	UnknownGiver = "Unknown"
	variousGiver = "Various"
)

func (g *generator) missionList() []Mission {
	groups := map[string][]gamedata.Contract{}
	for _, c := range g.Data.Contracts {
		if title := missionTitle(g.text(c.TitleKey)); title != "" {
			groups[title] = append(groups[title], c)
		}
	}
	out := make([]Mission, 0, len(groups))
	for title, list := range groups {
		m := Mission{Title: title}
		var givers, kinds, systems, items []string
		for _, c := range list {
			givers, kinds, systems = append(givers, g.giver(c)), append(kinds, g.kind(c)), append(systems, c.Systems...)
			m.Rep = max(m.Rep, c.Rep)
			for _, x := range c.Items {
				items = append(items, plain(g.text(x.NameKey)))
			}
			for _, i := range g.possible(c) {
				if tag := g.Data.Blueprints[i].Tag; !slices.Contains(m.Blueprints, tag) {
					m.Blueprints = append(m.Blueprints, tag)
				}
			}
		}
		m.Givers, m.Types, m.Systems = distinct(givers), distinct(kinds), distinct(systems)
		m.Items = distinct(items)
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Mission) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.Title, b.Title))
	})
	return out
}

// possible returns the blueprints a contract can give that have a name.
func (g *generator) possible(c gamedata.Contract) []int {
	var out []int
	for _, r := range c.Rewards {
		for _, i := range g.Data.Pools[r.Pool].Items {
			if !slices.Contains(out, i) && g.text(g.Data.Blueprints[i].NameKey) != "" {
				out = append(out, i)
			}
		}
	}
	return out
}

func (g *generator) giver(c gamedata.Contract) string {
	v := plain(g.text(c.GiverKey))
	if filledIn.MatchString(v) {
		return variousGiver
	}
	return cmp.Or(v, UnknownGiver)
}

func (g *generator) kind(c gamedata.Contract) string {
	v := []rune(plain(g.text(c.KindKey)))
	if len(v) == 0 {
		return OtherType
	}
	v[0] = unicode.ToUpper(v[0])
	return string(v)
}

// Sources lists the missions that can give one blueprint.
func (in Input) Sources(tag string) []Source {
	g := generator{Input: in}
	index := slices.IndexFunc(in.Data.Blueprints, func(b gamedata.Blueprint) bool { return b.Tag == tag })
	groups := map[string][]gamedata.Contract{}
	for _, c := range in.Data.Contracts {
		title := missionTitle(g.text(c.TitleKey))
		c.Rewards = slices.DeleteFunc(slices.Clone(c.Rewards), func(r gamedata.Reward) bool { return !slices.Contains(in.Data.Pools[r.Pool].Items, index) })
		if title != "" && len(c.Rewards) > 0 {
			groups[title] = append(groups[title], c)
		}
	}
	out := []Source{}
	for title, list := range groups {
		out = append(out, Source{title, g.details(list)})
	}
	slices.SortFunc(out, func(a, b Source) int { return cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out
}

// Mission returns the details of the mission with this title, its text in the game, and where it
// gives each blueprint, by tag, if that is not everywhere.
func (in Input) Mission(title string) (Source, string, map[string]string) {
	g := generator{Input: in}
	var list []gamedata.Contract
	text := ""
	for _, c := range in.Data.Contracts {
		if missionTitle(g.text(c.TitleKey)) == title {
			list = append(list, c)
			text = cmp.Or(text, filledIn.ReplaceAllString(plain(strings.ReplaceAll(g.text(c.DescKey), `\n`, "\n")), "..."))
		}
	}
	places := map[string][]string{}
	var all []string
	for _, c := range list {
		all = append(all, where(c)...)
		for _, i := range g.possible(c) {
			tag := in.Data.Blueprints[i].Tag
			places[tag] = append(places[tag], where(c)...)
		}
	}
	only := map[string]string{}
	for tag, p := range places {
		if text := joined(p); text != joined(all) {
			only[tag] = text
		}
	}
	return Source{title, g.details(list)}, text, only
}

func where(c gamedata.Contract) []string {
	if c.Place != "" {
		return []string{c.Place}
	}
	return c.Systems
}

func (g *generator) details(list []gamedata.Contract) []string {
	var givers, kinds, places, ranks, notes []string
	var chances, fees, times []int
	possible := map[int]bool{}
	illegal, alone := 0, 0
	for _, c := range list {
		givers, kinds = append(givers, g.giver(c)), append(kinds, g.kind(c))
		places = append(places, where(c)...)
		for _, f := range c.Flags {
			notes = append(notes, map[string]string{"Unique": "only once", "Chain": "part of a chain", "Starter": "starter mission"}[f])
		}
		fees, times = append(fees, c.Fee), append(times, c.Minutes)
		if c.Illegal {
			illegal++
		}
		if c.Alone {
			alone++
		}
		for _, r := range c.Rewards {
			chances = append(chances, int(r.Chance*100))
			ranks = append(ranks, poolRank(g.Data.Pools[r.Pool].Name))
		}
		for _, i := range g.possible(c) {
			possible[i] = true
		}
	}
	missing := 0
	for i := range possible {
		if !g.Owned[g.Data.Blueprints[i].Tag] {
			missing++
		}
	}
	for text, n := range map[string]int{"illegal": illegal, "cannot be shared": alone} {
		if n == len(list) && n > 0 {
			notes = append(notes, text)
		} else if n > 0 {
			notes = append(notes, text+" in some versions")
		}
	}
	var out []string
	add := func(label, value, unit string) {
		if value != "" {
			out = append(out, label+": "+value+unit)
		}
	}
	add("From", joined(givers), "")
	add("Type", joined(kinds), "")
	add("Where", joined(places), "")
	add("Chance of a blueprint", span(chances), "%")
	if len(possible) > 0 {
		add("Possible blueprints", fmt.Sprintf("%d, you are missing %d", len(possible), missing), "")
	}
	add("Blueprint rank", strings.ReplaceAll(joined(ranks), "Rank ", ""), "")
	add("Item rewards", g.rewards(list), "")
	add("Difficulty", rating(list), "")
	if len(list) > 0 {
		add("Cooldown", cooldowns(list), "")
	}
	add("Expected time", span(times), " min")
	add("Entry fee", span(fees), " aUEC")
	for _, l := range g.reputation(list) {
		out = append(out, markup.ReplaceAllString(l, ""))
	}
	add("Notes", joined(notes), "")
	return out
}

// rewards names the items, with the lowest and highest amount of all versions.
func (g *generator) rewards(list []gamedata.Contract) string {
	amounts := map[string][]int{}
	var items []string
	for _, c := range list {
		for _, x := range c.Items {
			name := plain(g.text(x.NameKey))
			items, amounts[name] = append(items, name), append(amounts[name], x.Amount)
		}
	}
	items = distinct(items)
	for i, name := range items {
		if n := span(amounts[name]); n != "1" {
			items[i] = n + "x " + name
		}
	}
	return strings.Join(items, ", ")
}

func plain(v string) string { return strings.TrimSpace(markup.ReplaceAllString(v, "")) }

// distinct returns the different names in a list, in order.
func distinct(list []string) []string {
	return slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(list))), func(v string) bool { return v == "" })
}

func joined(list []string) string { return strings.Join(distinct(list), ", ") }
