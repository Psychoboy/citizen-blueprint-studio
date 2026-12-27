package owned

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	sizePrefix = regexp.MustCompile(`^s[01]?\d\s+`)
	markup     = regexp.MustCompile(`</?\w+>`)
	brackets   = regexp.MustCompile(`^\s*[\[({<][^\])}>]*[\])}>]\s*|\s*[\[({<][^\])}>]*[\])}>]\s*$`)
)

func normalize(name string) string {
	name = markup.ReplaceAllString(name, "")
	return sizePrefix.ReplaceAllString(strings.ToLower(strings.Join(strings.Fields(name), " ")), "")
}

// Names finds blueprints by any name they are known to have.
type Names map[string][]string

func (n Names) Add(tag, name string) {
	if key := normalize(name); key != "" && !slices.Contains(n[key], tag) {
		n[strings.Clone(key)] = append(n[key], tag)
	}
}

// Lookup returns every blueprint a name can mean. A name nothing has is tried again without the
// tags an earlier version of the game text may have added.
func (n Names) Lookup(name string) []string {
	key := normalize(name)
	if found := n[key]; found != nil {
		return found
	}
	key = normalize(brackets.ReplaceAllString(key, ""))
	if found := n[key]; found != nil {
		return found
	}
	for i := range key {
		if i > 0 && key[i-1] == ' ' && isTag(key[:i]) {
			if found := n[key[i:]]; found != nil {
				return found
			}
		}
	}
	return nil
}

// isTag keeps a new item such as "Golden Guard" from being taken for a tagged "Guard".
func isTag(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !strings.ContainsRune(" '-\"", r) })
}
