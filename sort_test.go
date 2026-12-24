package main

import (
	"testing"

	"github.com/imagvfx/forge"
)

func TestSortEntries(t *testing.T) {
	ent := func(path, typ, due string) *forge.Entry {
		e := &forge.Entry{Path: path, Type: typ, Property: make(map[string]*forge.Property)}
		e.Property["due"] = &forge.Property{Name: "due", Type: "date", Value: due}
		return e
	}
	ents := func() []*forge.Entry {
		return []*forge.Entry{
			ent("/s1/shot/sq01/010/comp", "part", "2026-01-03"),
			ent("/s1/shot/sq01/010/fx", "part", ""),
			ent("/s1/shot/sq01/010/sub", "shot", "2026-01-01"),
			ent("/s1/shot/sq01/010/light", "part", "2026-01-02"),
		}
	}
	cases := []struct {
		label   string
		sorters map[string]Sorter
		want    []string
	}{
		{
			label:   "no sorter",
			sorters: nil,
			want:    []string{"/s1/shot/sq01/010/comp", "/s1/shot/sq01/010/fx", "/s1/shot/sq01/010/light", "/s1/shot/sq01/010/sub"},
		},
		{
			label:   "ascending",
			sorters: map[string]Sorter{"part": {Property: "due"}},
			want:    []string{"/s1/shot/sq01/010/light", "/s1/shot/sq01/010/comp", "/s1/shot/sq01/010/fx", "/s1/shot/sq01/010/sub"},
		},
		{
			label:   "descending",
			sorters: map[string]Sorter{"part": {Property: "due", Descending: true}},
			want:    []string{"/s1/shot/sq01/010/comp", "/s1/shot/sq01/010/light", "/s1/shot/sq01/010/fx", "/s1/shot/sq01/010/sub"},
		},
	}
	for _, c := range cases {
		got := ents()
		sortEntries(got, c.sorters)
		for i, e := range got {
			if e.Path != c.want[i] {
				t.Fatalf("%s: got %v at %d, want %v", c.label, e.Path, i, c.want[i])
			}
		}
	}
}
