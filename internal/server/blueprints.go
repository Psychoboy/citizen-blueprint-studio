package server

import (
	"cmp"
	"errors"
	"log"
	"maps"
	"slices"
	"strings"
	"time"

	"citizen-blueprint-studio/internal/generate"
	"citizen-blueprint-studio/internal/owned"
)

type blueprintRow struct {
	Tag   string `json:"tag"`
	Name  string `json:"name"`
	Owned bool   `json:"owned"`
	// Only the Blueprints page shows the rest.
	Type     string `json:"type,omitempty"`
	Maker    string `json:"maker,omitempty"`
	Missions int    `json:"missions"`
	Recipe   bool   `json:"recipe"`
	// Where is set if a mission gives it only in some places.
	Where string `json:"where,omitempty"`
}

type blueprintPage struct {
	Total int            `json:"total"`
	Owned int            `json:"owned"`
	All   int            `json:"all"`
	Rows  []blueprintRow `json:"rows"`
}

// blueprintFilter is what the page asks for. An empty field lets everything through.
type blueprintFilter struct{ text, owned, kind, maker, mission, material string }

func (o *opened) search(f blueprintFilter, offset int) blueprintPage {
	p := blueprintPage{All: len(o.blueprints), Rows: []blueprintRow{}}
	// A complete title means that mission only, not others that contain the same words.
	fits := hasWords
	if slices.ContainsFunc(o.blueprints, func(b generate.Blueprint) bool { return slices.Contains(b.Missions, f.mission) }) {
		fits = func(title, picked string) bool { return title == picked }
	}
	for _, b := range o.blueprints {
		have := o.owned[b.Tag]
		if have {
			p.Owned++
		}
		if f.owned == "owned" && !have || f.owned == "missing" && have ||
			f.kind != "" && f.kind != b.Type || f.maker != "" && f.maker != b.Maker ||
			f.material != "" && !slices.Contains(b.Materials, f.material) ||
			!hasWords(b.Name+" "+b.English+" "+b.Tag, f.text) ||
			f.mission != "" && !slices.ContainsFunc(b.Missions, func(title string) bool { return fits(title, f.mission) }) {
			continue
		}
		if p.Total >= offset && len(p.Rows) < pageSize {
			p.Rows = append(p.Rows, o.row(b))
		}
		p.Total++
	}
	return p
}

func (o *opened) row(b generate.Blueprint) blueprintRow {
	return blueprintRow{Tag: b.Tag, Name: b.Name, Owned: o.owned[b.Tag], Type: b.Type, Maker: b.Maker, Missions: len(b.Missions), Recipe: len(b.Materials) > 0}
}

func hasWords(text, words string) bool {
	text = strings.ToLower(text)
	return !slices.ContainsFunc(strings.Fields(strings.ToLower(words)), func(w string) bool { return !strings.Contains(text, w) })
}

type blueprintChoices struct {
	Types     []string `json:"types"`
	Makers    []string `json:"makers"`
	Missions  []string `json:"missions"`
	Materials []string `json:"materials"`
}

func (o *opened) choices() blueprintChoices {
	types, makers, missions, materials := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, b := range o.blueprints {
		types[b.Type], makers[b.Maker] = true, true
		for _, title := range b.Missions {
			missions[title] = true
		}
		for _, name := range b.Materials {
			materials[name] = true
		}
	}
	return blueprintChoices{sorted(types, generate.OtherType), sorted(makers, generate.UnknownMaker), sorted(missions, ""), sorted(materials, "")}
}

// sorted lists the names in a set, with last at the end if it is there.
func sorted(set map[string]bool, last string) []string {
	hasLast := set[last]
	delete(set, last)
	out := slices.AppendSeq([]string{}, maps.Keys(set))
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
	})
	if hasLast {
		out = append(out, last)
	}
	return out
}

type importResult struct {
	Added int `json:"added"`
	Total int `json:"total"`
	// Unclear names belong to more than one blueprint, and Unknown ones to none.
	Unclear []string `json:"unclear"`
	Unknown []string `json:"unknown"`
}

// importOwned only adds. A tag says exactly which blueprint is meant, so it goes before the name.
func (s *Server) importOwned(e *opened, list []owned.Entry, source string) (any, error) {
	if len(e.blueprints) == 0 {
		return nil, errors.New("the game's blueprints could not be read")
	}
	known, exists := owned.Names{}, map[string]bool{}
	for _, b := range e.blueprints {
		exists[b.Tag] = true
		known.Add(b.Tag, b.English)
		known.Add(b.Tag, b.Name)
	}
	var tags []string
	out := importResult{Total: len(list), Unclear: []string{}, Unknown: []string{}}
	note := func(to *[]string, name string) {
		if !slices.Contains(*to, name) {
			*to = append(*to, name)
		}
	}
	for _, x := range list {
		if exists[x.Tag] {
			tags = append(tags, x.Tag)
			continue
		}
		switch found := known.Lookup(x.Name); len(found) {
		case 0:
			note(&out.Unknown, cmp.Or(x.Name, x.Tag))
		case 1:
			tags = append(tags, found[0])
		default:
			if !slices.ContainsFunc(found, func(t string) bool { return e.owned[t] }) {
				note(&out.Unclear, x.Name)
			}
		}
	}
	var err error
	out.Added, err = s.owned.Set(e.dataDir, e.channel, true, tags...)
	log.Printf("%s: new blueprints from %s: %d", e.channel.Name, source, out.Added)
	return out, err
}

type exportFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

func (o *opened) ownedEntries() []owned.Entry {
	var list []owned.Entry
	left := maps.Clone(o.owned)
	for _, b := range o.blueprints {
		if left[b.Tag] {
			list = append(list, owned.Entry{Tag: b.Tag, Name: b.English, Type: b.Type})
			delete(left, b.Tag)
		}
	}
	// Blueprints this build of the game does not have are kept too.
	for _, tag := range slices.Sorted(maps.Keys(left)) {
		list = append(list, owned.Entry{Tag: tag, Name: tag})
	}
	return list
}

func (o *opened) export(asCSV bool) (exportFile, error) {
	list, now := o.ownedEntries(), time.Now()
	out := exportFile{Name: "blueprints-" + o.channel.ID + "-" + now.Format("2006-01-02")}
	var err error
	if asCSV {
		out.Name += ".csv"
		out.Text, err = owned.CSV(list)
	} else {
		out.Name += ".json"
		out.Text, err = owned.JSON(list, now)
	}
	return out, err
}
