package secret

import (
	"path/filepath"
	"testing"
)

func TestSealBindsToItsPlace(t *testing.T) {
	box, err := NewBox(NewKey())
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("users/1", "value")
	if err != nil {
		t.Fatal(err)
	}
	var got string
	if err := box.Open("users/1", sealed, &got); err != nil || got != "value" {
		t.Errorf("got %q, %v", got, err)
	}
	if box.Open("users/2", sealed, &got) == nil {
		t.Error("a sealed value was opened in another place")
	}
	other, _ := NewBox(NewKey())
	if other.Open("users/1", sealed, &got) == nil {
		t.Error("another key opened the value")
	}
}

func TestKeyFileStays(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key")
	first, err := OpenKeyFile(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := OpenKeyFile(path)
	if err != nil || string(first) != string(second) {
		t.Error("the key changed")
	}
}
