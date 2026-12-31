package console

import (
	"regexp"
	"slices"
	"testing"
)

var placeholder = regexp.MustCompile(`\{\w+\}`)

func TestBothLanguagesAreComplete(t *testing.T) {
	for key, text := range persian {
		other, ok := english[key]
		if !ok {
			t.Errorf("%s has no English text", key)
		}
		if a, b := placeholder.FindAllString(text, -1), placeholder.FindAllString(other, -1); !slices.Equal(a, b) {
			t.Errorf("%s: the values are %v and %v", key, a, b)
		}
	}
	if len(persian) != len(english) {
		t.Errorf("%d Persian and %d English texts", len(persian), len(english))
	}
}
