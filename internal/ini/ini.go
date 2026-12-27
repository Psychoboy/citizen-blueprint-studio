// Package ini reads and writes the game's localization format: one key=value per line,
// UTF-8 with a byte order mark and Windows line endings.
package ini

import (
	"bytes"
	"io"
	"strings"
)

const bom = "\ufeff"

type Entry struct {
	Key   string
	Value string
}

// Parse keeps the order of the file. Stock keys can end in a type such as ",P", which is dropped.
func Parse(text string) []Entry {
	text = strings.TrimPrefix(text, bom)
	out := make([]Entry, 0, strings.Count(text, "\n")+1)
	for line := range strings.Lines(text) {
		key, value, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "=")
		key, _, _ = strings.Cut(key, ",")
		if key = strings.TrimSpace(key); ok && key != "" {
			out = append(out, Entry{key, value})
		}
	}
	return out
}

// Pick reads only the wanted keys, given and returned in their folded form.
func Pick(text []byte, wanted map[string]bool) map[string]string {
	out := map[string]string{}
	for line := range bytes.Lines(bytes.TrimPrefix(text, []byte(bom))) {
		key, value, ok := bytes.Cut(bytes.TrimRight(line, "\r\n"), []byte("="))
		key, _, _ = bytes.Cut(key, []byte(","))
		if fold := bytes.ToLower(bytes.TrimSpace(key)); ok && wanted[string(fold)] {
			out[string(fold)] = string(value)
		}
	}
	return out
}

// Write streams the file, so the whole text is never held twice.
func Write(w io.Writer, entries func(yield func(Entry) bool)) {
	io.WriteString(w, bom)
	for e := range entries {
		for _, s := range [...]string{e.Key, "=", e.Value, "\r\n"} {
			io.WriteString(w, s)
		}
	}
}

// Fold is the form keys are compared in.
func Fold(key string) string { return strings.ToLower(key) }
