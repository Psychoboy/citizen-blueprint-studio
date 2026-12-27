package smartcitizen

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	if got, err := parse(`["Abrade Scraper Module", "INK"]`); err != nil || len(got) != 2 || got[1] != "INK" {
		t.Errorf("got %v, %v", got, err)
	}
	for _, none := range []string{"", "[]"} {
		if _, err := parse(none); !errors.Is(err, ErrNone) {
			t.Errorf("%q: %v", none, err)
		}
	}
	if _, err := parse("{"); err == nil || errors.Is(err, ErrNone) {
		t.Errorf("damaged list: %v", err)
	}
}
