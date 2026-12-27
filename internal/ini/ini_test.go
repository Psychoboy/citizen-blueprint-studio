package ini

import (
	"slices"
	"strings"
	"testing"
)

func format(text string) string {
	var b strings.Builder
	Write(&b, slices.Values(Parse(text)))
	return b.String()
}

func TestRoundTrip(t *testing.T) {
	in := "\ufeffOne=a=b\r\nTwo,P=line\\nbreak ~mission(X|Y)\r\nempty=\r\nnot an entry\r\n"
	got := format(in)
	want := "\ufeffOne=a=b\r\nTwo=line\\nbreak ~mission(X|Y)\r\nempty=\r\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
	if format(got) != want {
		t.Error("a second pass changed the file")
	}
}

func TestPick(t *testing.T) {
	got := Pick([]byte("\ufeffOne,P=a=b\r\nTwo=2\r\nTHREE=\r\nplain\r\n"), map[string]bool{"one": true, "three": true, "plain": true})
	if len(got) != 2 || got["one"] != "a=b" || got["three"] != "" {
		t.Errorf("got %q", got)
	}
}
