package owned

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// Entry is one owned blueprint in an exported file. Files of other programs may lack the tag.
type Entry struct {
	Tag, Name, Type string
}

type jsonFile struct {
	Version    int         `json:"version"`
	ExportedAt string      `json:"exportedAt"`
	Missions   []struct{}  `json:"missions"`
	Blueprints []jsonEntry `json:"blueprints"`
}

type jsonEntry struct {
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	Completed bool   `json:"completed"`
	Favorite  bool   `json:"favorite"`
}

// JSON writes the shape SCMDB and Smart Citizen export.
func JSON(list []Entry, now time.Time) (string, error) {
	f := jsonFile{1, now.UTC().Format(time.RFC3339), []struct{}{}, []jsonEntry{}}
	for _, e := range list {
		f.Blueprints = append(f.Blueprints, jsonEntry{e.Tag, e.Name, true, false})
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(f)
	return b.String(), err
}

// CSV starts with a mark that tells Excel the text is UTF-8.
func CSV(list []Entry) (string, error) {
	var b strings.Builder
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	w.Write([]string{"name", "type", "tag"})
	for _, e := range list {
		w.Write([]string{e.Name, e.Type, e.Tag})
	}
	w.Flush()
	return b.String(), w.Error()
}

// ParseFile reads the owned blueprints from a file this app, Smart Citizen or SCMDB exported.
func ParseFile(text string) ([]Entry, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if text == "" {
		return nil, errors.New("the file is empty")
	}
	if text[0] == '{' || text[0] == '[' {
		return parseJSON(text)
	}
	return parseCSV(text)
}

func parseJSON(text string) ([]Entry, error) {
	var f struct {
		Blueprints []struct {
			Tag     string `json:"tag"`
			Name    string `json:"name"`
			Product string `json:"productName"`
			// SCMDB also lists favorites that are not owned.
			Completed *bool `json:"completed"`
		} `json:"blueprints"`
	}
	if err := json.Unmarshal([]byte(text), &f); err != nil || f.Blueprints == nil {
		return nil, errors.New("this JSON file has no blueprint list")
	}
	var out []Entry
	for _, b := range f.Blueprints {
		if b.Completed == nil || *b.Completed {
			out = append(out, Entry{Tag: b.Tag, Name: cmp.Or(b.Name, b.Product)})
		}
	}
	return out, nil
}

func parseCSV(text string) ([]Entry, error) {
	head, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	// Excel writes the separator of the user's region.
	for _, sep := range []rune{';', '\t'} {
		if strings.Count(head, string(sep)) > strings.Count(head, string(r.Comma)) {
			r.Comma = sep
		}
	}
	rows, err := r.ReadAll()
	if err != nil {
		return nil, errors.New("this CSV file could not be read")
	}
	for i, name := range rows[0] {
		rows[0][i] = strings.ToLower(strings.TrimSpace(name))
	}
	column := func(name string) func([]string) string {
		i := slices.Index(rows[0], name)
		return func(row []string) string {
			if i < 0 || i >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[i])
		}
	}
	has := func(name string) bool { return slices.Contains(rows[0], name) }
	switch {
	case !has("name") && !has("tag"):
		return nil, errors.New(`this file has no blueprint list. A CSV file needs a "name" or "tag" column`)
	case has("default") && !has("owned"):
		return nil, errors.New("this SCMDB table lists every blueprint, not only yours. Sign in to SCMDB before you export it, or use Export JSON on your SCMDB profile")
	}
	name, inGame, tag, have := column("name"), column("in-game name"), column("tag"), column("owned")
	var out []Entry
	for _, row := range rows[1:] {
		e := Entry{Tag: tag(row), Name: cmp.Or(inGame(row), name(row))}
		if has("owned") && !slices.Contains([]string{"yes", "true", "1"}, strings.ToLower(have(row))) || e.Tag == "" && e.Name == "" {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}
