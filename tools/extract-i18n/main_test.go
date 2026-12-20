package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExtract(t *testing.T) {
	dir := t.TempDir()
	outfile := filepath.Join(dir, "locales", "en.json")
	initial := map[string]string{
		"js.direct_one": "one",
		"obsolete":      "obsolete",
		"still.used":    "translated",
	}
	if err := os.MkdirAll(filepath.Dir(outfile), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outfile, data, 0o644); err != nil {
		t.Fatal(err)
	}

	count, added, removed, err := extract(
		filepath.Join("testdata", "static"), outfile, true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if count != 6 || added != 4 || removed != 1 {
		t.Fatalf("extract() = (%d, %d, %d), want (6, 4, 1)",
			count, added, removed)
	}

	data, err = os.ReadFile(outfile)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"html.label":          "html.label",
		"html.placeholder":    "html.placeholder",
		"js.direct_one":       "one",
		"js.escaped \" quote": "js.escaped \" quote",
		"js.single-quoted":    "js.single-quoted",
		"still.used":          "translated",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("generated catalog = %#v, want %#v", got, want)
	}
}
