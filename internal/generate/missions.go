package generate

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"citizen-blueprint-studio/internal/gamedata"
	"citizen-blueprint-studio/internal/ini"
)

// Missions chooses what is added to mission text.
type Missions struct {
	Blueprints bool `json:"blueprints"`
	Owned      bool `json:"owned"`
	ItemTags   bool `json:"itemTags"`
	Type       bool `json:"type"`
	Difficulty bool `json:"difficulty"`
	Cooldown   bool `json:"cooldown"`
	Reputation bool `json:"reputation"`
	TitleBP    bool `json:"titleBlueprint"`
	TitleRep   bool `json:"titleReputation"`
}

func DefaultMissions() Missions {
	return Missions{true, true, true, true, true, true, true, true, true}
}

type Input struct {
	Names    []string
	Language Text
	English  Text
	Data     *gamedata.Data
	Owned    map[string]bool
	Tags     Tags
	Missions Missions
}

type generator struct {
	Input
	items map[string]details
	out   map[string]string
}

type Result struct {
	// Text is the new text of every string that gets a tag or mission info, by lower case key.
	Text       map[string]string
	Blueprints []Blueprint
	Missions   []Mission
	Examples   []Example
}

func (in Input) Run() Result {
	g := generator{in, items(in.Names, in.English), map[string]string{}}
	for fold, d := range g.items {
		if v, ok := in.Language(fold); ok {
			if t := in.Tags.apply(v, d); t != v {
				g.out[fold] = t
			}
		}
	}
	r := Result{Text: g.out, Examples: g.examples()}
	if in.Data == nil {
		return r
	}
	g.missions()
	r.Missions = g.missionList()
	r.Blueprints = g.blueprints(r.Missions)
	return r
}

func (g *generator) text(key string) string {
	v, _ := g.Language(ini.Fold(key))
	return v
}

func (g *generator) missions() {
	older, byDesc := map[string][]gamedata.Older{}, map[string][]gamedata.Older{}
	for _, m := range g.Data.Older {
		if _, ok := g.Language(ini.Fold(m.TitleKey)); ok && m.TitleKey != "" {
			older[ini.Fold(m.TitleKey)] = append(older[ini.Fold(m.TitleKey)], m)
		}
		if fold := ini.Fold(m.DescKey); fold != "" && fold != ini.Fold(m.TitleKey) {
			byDesc[fold] = append(byDesc[fold], m)
		}
	}
	for fold, list := range byDesc {
		g.olderDescription(fold, list)
	}

	groups := map[string][]gamedata.Contract{}
	var titles []string
	for _, c := range g.Data.Contracts {
		fold := ini.Fold(c.TitleKey)
		if groups[fold] == nil {
			titles = append(titles, fold)
		}
		groups[fold] = append(groups[fold], c)
	}
	slices.Sort(titles)
	withList := map[string]bool{}
	for _, title := range titles {
		list := groups[title]
		slices.SortStableFunc(list, func(a, b gamedata.Contract) int {
			if a.Place != b.Place && (a.Place == "Stanton" || b.Place == "Stanton") {
				if a.Place == "Stanton" {
					return -1
				}
				return 1
			}
			return cmp.Compare(a.Place, b.Place)
		})
		g.title(title, list, older[title])
		g.dropOlder(title, list, older[title])
		g.descriptions(title, list, withList)
	}
	for title, list := range older {
		if groups[title] == nil || !slices.ContainsFunc(groups[title], func(c gamedata.Contract) bool { return c.Rep > 0 }) {
			var rep []int
			for _, m := range list {
				rep = append(rep, m.Rep)
			}
			g.addToTitle(title, g.repTag(rep))
		}
	}
}

func (g *generator) addToTitle(fold, tags string) {
	if tags == "" {
		return
	}
	v, ok := g.out[fold]
	if !ok {
		if v, ok = g.Language(fold); !ok {
			return
		}
	}
	g.out[fold] = v + tags
}

func (g *generator) title(fold string, list []gamedata.Contract, older []gamedata.Older) {
	tags := ""
	if g.Missions.TitleBP {
		tags = g.blueprintTag(list, older)
	}
	var rep []int
	for _, c := range list {
		rep = append(rep, c.Rep)
	}
	g.addToTitle(fold, tags+g.repTag(rep))
}

// blueprintTag is [BP] when every version of a mission gives a blueprint for certain, and
// [BP?] when only some do or it depends on luck.
func (g *generator) blueprintTag(list []gamedata.Contract, older []gamedata.Older) string {
	all, sure, some := true, true, false
	total, with := map[string]int{}, map[string]bool{}
	descs := map[string]bool{}
	complete := true
	for _, c := range list {
		has := len(c.Rewards) > 0
		all, some = all && has, some || has
		if c.DescKey != "" {
			descs[ini.Fold(c.DescKey)] = true
			total[c.DescKey]++
			with[c.DescKey] = with[c.DescKey] || has
		}
		for _, r := range c.Rewards {
			sure = sure && r.Chance >= 1
			for _, i := range g.Data.Pools[r.Pool].Items {
				complete = complete && g.Owned[g.Data.Blueprints[i].Tag]
			}
		}
	}
	if !some {
		return ""
	}
	if g.Missions.Owned && complete {
		return " <EM4>[BP Complete]</EM4>"
	}
	for k, n := range total {
		if !with[k] && 2*n > sum(total) {
			return ""
		}
	}
	haul := slices.ContainsFunc(older, func(m gamedata.Older) bool { return m.Haul && !descs[ini.Fold(m.DescKey)] })
	if all && sure && !haul {
		return " <EM4>[BP]</EM4>"
	}
	return " <EM4>[BP?]</EM4>"
}

func sum(m map[string]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}

func (g *generator) repTag(rep []int) string {
	n := span(rep)
	if !g.Missions.TitleRep || n == "" {
		return ""
	}
	return " <EM4>[" + n + " Rep]</EM4>"
}

func thousands(n int) string {
	s := strconv.Itoa(max(n, -n))
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if n < 0 {
		return "-" + s
	}
	return s
}

func line(label, value string) string { return "<EM4>" + label + ":</EM4> " + value }

func header(name string) string { return "<EM3>" + name + "</EM3>" }

func (g *generator) typeLine(flags []string) []string {
	if !g.Missions.Type {
		return nil
	}
	if len(flags) == 0 {
		return []string{line("Mission Type", "Standard")}
	}
	return []string{line("Mission Type", strings.Join(flags, ", "))}
}

// span writes the lowest and highest of the positive numbers, as 3 or 3-5.
func span(list []int) string {
	list = slices.DeleteFunc(slices.Clone(list), func(n int) bool { return n <= 0 })
	if len(list) == 0 {
		return ""
	}
	low, high := slices.Min(list), slices.Max(list)
	if low == high {
		return thousands(low)
	}
	return thousands(low) + "-" + thousands(high)
}

// each collects one value per mission, leaving out repeats.
func each[M any, V comparable](list []M, value func(M) V) []V {
	var out []V
	for _, m := range list {
		if v := value(m); !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func (g *generator) olderDescription(fold string, list []gamedata.Older) {
	base, ok := g.Language(fold)
	if !ok {
		return
	}
	var flags []string
	for _, m := range list {
		flags = append(flags, m.Flags...)
	}
	lines := g.typeLine(each(flags, func(f string) string { return f }))
	if n := span(each(list, func(m gamedata.Older) int { return m.Difficulty })); g.Missions.Difficulty && n != "" {
		lines = append(lines, line("Difficulty (1-7)", n+"/7"))
	}
	if g.Missions.Cooldown {
		lines = append(lines, line("Cooldown", strings.Join(each(list, func(m gamedata.Older) string { return cooldown(m.Cooldown) }), " or ")))
	}
	if n := span(each(list, func(m gamedata.Older) int { return m.Rep })); g.Missions.Reputation && n != "" {
		lines = append(lines, line("Rep", n))
	}
	if len(lines) > 0 {
		g.out[fold] = base + `\n\n` + header("MISSION DETAILS") + `\n` + strings.Join(lines, `\n`)
	}
}

// dropOlder removes the info of older missions that share a [BP] title but give no blueprint,
// so the title never promises something the text does not show. Hauls keep theirs.
func (g *generator) dropOlder(title string, list []gamedata.Contract, older []gamedata.Older) {
	if !slices.ContainsFunc(list, func(c gamedata.Contract) bool { return len(c.Rewards) > 0 }) {
		return
	}
	for _, m := range older {
		if !m.Haul && !slices.ContainsFunc(list, func(c gamedata.Contract) bool { return strings.EqualFold(c.DescKey, m.DescKey) }) {
			delete(g.out, ini.Fold(m.DescKey))
		}
	}
}

func (g *generator) descriptions(title string, list []gamedata.Contract, withList map[string]bool) {
	var order []string
	byDesc := map[string][]gamedata.Contract{}
	for _, c := range list {
		fold := ini.Fold(c.DescKey)
		if fold == "" || fold == title {
			continue
		}
		if byDesc[fold] == nil {
			order = append(order, fold)
		}
		byDesc[fold] = append(byDesc[fold], c)
	}
	for _, fold := range order {
		base, ok := g.Language(fold)
		_, written := withList[fold]
		has := slices.ContainsFunc(byDesc[fold], func(c gamedata.Contract) bool { return len(c.Rewards) > 0 })
		// Several missions can share one description. The first one that lists blueprints wins.
		if !ok || written && (withList[fold] || !has) {
			continue
		}
		withList[fold] = has
		if text := g.description(byDesc[fold]); text != "" {
			g.out[fold] = base + text
		} else {
			delete(g.out, fold)
		}
	}
}

func (g *generator) description(list []gamedata.Contract) string {
	var flags []string
	all, chance := true, 0.0
	for _, c := range list {
		for _, f := range c.Flags {
			if !slices.Contains(flags, f) {
				flags = append(flags, f)
			}
		}
		for _, r := range c.Rewards {
			chance = max(chance, r.Chance)
		}
		all = all && len(c.Rewards) > 0
	}

	text, note := "", ""
	lines := g.typeLine(flags)
	if difficulty := rating(list); g.Missions.Difficulty && difficulty != "" {
		lines = append(lines, line("Difficulty (1-7)", difficulty))
	}
	if g.Missions.Cooldown {
		lines = append(lines, line("Cooldown", cooldowns(list)))
	}
	if g.Missions.Reputation {
		lines = append(lines, g.reputation(list)...)
	}
	if g.Missions.Blueprints && chance > 0 {
		text = `\n\n` + header("POTENTIAL BLUEPRINTS") + `\n` + g.blueprintList(list)
		percent := int(chance * 100)
		switch {
		case !all:
			which, who := "some variants", "some variants award"
			if names := rewarding(list); len(names) > 0 {
				which = strings.Join(names, ", ")
				who = "the " + which + " variants award"
				if len(names) == 1 {
					who = "the " + which + " variant awards"
				}
			}
			lines = append(lines, line("Blueprint Reward", fmt.Sprintf("%d%% chance (%s only)", percent, which)))
			note = `\n\n<EM4>? = only ` + who + ` blueprints</EM4>`
		case percent < 100:
			lines = append(lines, line("Blueprint Reward", fmt.Sprintf("%d%% chance", percent)))
		default:
			lines = append(lines, line("Blueprint Reward", "Guaranteed"))
		}
	}
	if len(lines) > 0 {
		text += `\n\n` + header("MISSION DETAILS") + `\n` + strings.Join(lines, `\n`)
	}
	return text + note
}

func rating(list []gamedata.Contract) string {
	var parts []string
	for i, name := range [...]string{"Combat", "Complexity", "Risk", "Knowledge"} {
		if n := span(each(list, func(c gamedata.Contract) int { return c.Difficulty[i] })); n != "" {
			parts = append(parts, name+" "+n+"/7")
		}
	}
	return strings.Join(parts, " | ")
}

// rewarding names the versions that give a blueprint by the first thing that no other version
// shares: the internal name, the place or the reputation. It is empty if nothing tells them apart.
func rewarding(list []gamedata.Contract) []string {
	for _, name := range [...]func(gamedata.Contract) string{
		func(c gamedata.Contract) string { return version(c.Name) },
		func(c gamedata.Contract) string { return c.Place },
		func(c gamedata.Contract) string { return thousands(c.Rep) + " Rep" },
	} {
		var with, without []string
		for _, c := range list {
			if len(c.Rewards) > 0 {
				with = append(with, name(c))
			} else {
				without = append(without, name(c))
			}
		}
		if !slices.ContainsFunc(with, func(n string) bool { return n == "" || slices.Contains(without, n) }) {
			return each(with, func(n string) string { return n })
		}
	}
	return nil
}

// version is the part of an internal mission name that tells its versions apart.
func version(name string) string {
	for _, p := range [...]string{"BountyHuntersGuild_Bounties_", "BountyHuntersGuild_Bounty_", "BountyHuntersGuild_"} {
		if tail, ok := strings.CutPrefix(name, p); ok {
			tail, _, _ = strings.Cut(tail, "_")
			return tail
		}
	}
	return name[strings.LastIndexByte(name, '_')+1:]
}

func duration(minutes int) string {
	hours, rest := minutes/60, minutes%60
	switch {
	case hours == 0:
		return fmt.Sprintf("%d min", rest)
	case minutes%1440 == 0:
		return fmt.Sprintf("%d d", minutes/1440)
	case rest == 0:
		return fmt.Sprintf("%d h", hours)
	}
	return fmt.Sprintf("%d h %d min", hours, rest)
}

func cooldown(c gamedata.Cooldown) string {
	text := "None"
	if c.Personal > 0 {
		text = duration(c.Personal)
	}
	// Abandoning nearly always costs a minute, so that is not worth showing.
	if c.Abandoned > 1 && c.Abandoned != c.Personal {
		text += " (abandon: " + duration(c.Abandoned) + ")"
	}
	return text
}

// cooldowns names what tells the versions apart when their cooldowns differ: the star
// system, or else the combat rating.
func cooldowns(list []gamedata.Contract) string {
	var order []gamedata.Cooldown
	by := map[gamedata.Cooldown][]gamedata.Contract{}
	for _, c := range list {
		if by[c.Cooldown] == nil {
			order = append(order, c.Cooldown)
		}
		by[c.Cooldown] = append(by[c.Cooldown], c)
	}
	if len(order) == 1 {
		return cooldown(order[0])
	}
	label := func(name func(gamedata.Contract) string) []string {
		var out []string
		for _, cd := range order {
			var parts []string
			for _, c := range by[cd] {
				if p := name(c); p != "" && !slices.Contains(parts, p) {
					parts = append(parts, p)
				}
			}
			out = append(out, strings.Join(parts, ", "))
		}
		if sorted := slices.Sorted(slices.Values(out)); sorted[0] == "" || len(slices.Compact(sorted)) < len(order) {
			return nil
		}
		return out
	}
	labels := label(func(c gamedata.Contract) string { return c.Place })
	if labels == nil {
		labels = label(func(c gamedata.Contract) string {
			if c.Difficulty[0] == 0 {
				return ""
			}
			return fmt.Sprintf("Combat %d/7", c.Difficulty[0])
		})
	}
	var parts []string
	for i, cd := range order {
		if labels != nil {
			parts = append(parts, labels[i]+": "+cooldown(cd))
		} else {
			parts = append(parts, cooldown(cd))
		}
	}
	if labels == nil {
		return strings.Join(parts, " or ")
	}
	return strings.Join(parts, "; ")
}

var track = regexp.MustCompile(`^Rep(?:Standing|Scope)_([A-Za-z]+)_`)

func (g *generator) reputation(list []gamedata.Contract) []string {
	type tier struct {
		rep, penalty int
		rank         string
	}
	var tiers []tier
	for _, c := range list {
		if t := (tier{c.Rep, c.Penalty, c.RankKey}); c.Rep > 0 && !slices.Contains(tiers, t) {
			tiers = append(tiers, t)
		}
	}
	slices.SortStableFunc(tiers, func(a, b tier) int { return a.rep - b.rep })
	var out []string
	for i, t := range tiers {
		label, group := g.text(t.rank), ""
		if m := track.FindStringSubmatch(t.rank); m != nil {
			group = cmp.Or(g.text("RepScope_"+m[1]+"_Name"), m[1])
		}
		if label == "" && len(tiers) > 1 {
			label = fmt.Sprintf("Tier %d", i+1)
		}
		value := thousands(t.rep) + " Rep"
		if label == "" {
			label, value = "Rep", thousands(t.rep)
		}
		if group != "" && group != label {
			value += " (" + group + ")"
		}
		if t.penalty < 0 && len(tiers) > 1 {
			value += " (Failure: " + thousands(t.penalty) + ")"
		}
		out = append(out, line(label, value))
		if t.penalty < 0 && len(tiers) == 1 {
			out = append(out, line("Failure Penalty", thousands(t.penalty)+" Rep"))
		}
	}
	return out
}

var (
	sizePrefix = regexp.MustCompile(`^S[01]?\d\s+`)
	rankRange  = regexp.MustCompile(`(?i)rank(\d+)(?:to(\d+))?`)
)

type entry struct {
	name  string
	owned bool
}

// blueprintList lists every blueprint the missions can give, in one section per place when
// the places give different ones.
func (g *generator) blueprintList(list []gamedata.Contract) string {
	type section struct {
		places, ranks []string
		items         []entry
	}
	var sections []*section
	seen := map[string]*section{}
	add := func(to *[]string, v string) {
		if v != "" && !slices.Contains(*to, v) {
			*to = append(*to, v)
		}
	}
	for _, c := range list {
		byRank := map[string][]int{}
		var ranks []string
		for _, r := range c.Rewards {
			p := g.Data.Pools[r.Pool]
			rank := poolRank(p.Name)
			if byRank[rank] == nil {
				ranks = append(ranks, rank)
			}
			byRank[rank] = append(byRank[rank], p.Items...)
		}
		for _, rank := range ranks {
			items := g.entries(byRank[rank])
			id := fmt.Sprint(items)
			if seen[id] == nil {
				seen[id] = &section{items: items}
				sections = append(sections, seen[id])
			}
			add(&seen[id].places, c.Place)
			add(&seen[id].ranks, rank)
		}
	}
	titles := make([]string, len(sections))
	count := map[string]int{}
	for i, s := range sections {
		slices.Sort(s.places)
		slices.Sort(s.ranks)
		parts := s.ranks
		if len(sections) > 1 || len(s.ranks) > 0 {
			parts = slices.Concat(s.places, s.ranks)
		}
		titles[i] = strings.Join(parts, ", ")
		count[titles[i]]++
	}
	var out []string
	for i, s := range sections {
		var b strings.Builder
		if len(sections) > 1 && (titles[i] == "" || count[titles[i]] > 1) {
			titles[i] = strings.TrimPrefix(titles[i]+", "+s.items[0].name+" Set", ", ")
		}
		if titles[i] != "" {
			b.WriteString("<EM4>[" + titles[i] + `]</EM4>\n`)
		}
		for j, e := range s.items {
			if j > 0 {
				b.WriteString(`\n`)
			}
			b.WriteString("- " + e.name)
			if e.owned && g.Missions.Owned {
				b.WriteString(" <EM4>[Owned]</EM4>")
			}
		}
		out = append(out, b.String())
	}
	slices.Sort(out)
	return strings.Join(out, `\n\n`)
}

// entries names blueprints for the list. Two with the same name are one line, owned only if both are.
func (g *generator) entries(items []int) []entry {
	owned := map[string]bool{}
	var names []string
	for _, i := range items {
		bp := g.Data.Blueprints[i]
		name := g.blueprintName(bp)
		if was, ok := owned[name]; ok {
			owned[name] = was && g.Owned[bp.Tag]
			continue
		}
		names = append(names, name)
		owned[name] = g.Owned[bp.Tag]
	}
	slices.Sort(names)
	out := make([]entry, len(names))
	for i, n := range names {
		out[i] = entry{n, owned[n]}
	}
	return out
}

func (g *generator) blueprintName(bp gamedata.Blueprint) string {
	name := strings.TrimSpace(sizePrefix.ReplaceAllString(g.text(bp.NameKey), ""))
	if name == "" {
		return strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(bp.Tag, "BP_CRAFT_"), "_", " "))
	}
	if d := g.items[ini.Fold(bp.NameKey)]; g.Missions.ItemTags && d.group == "components" {
		return g.Tags.apply(name, d)
	}
	return name
}
