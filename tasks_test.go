package main

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/imagvfx/forge"
)

func TestFoldIntoLeaves(t *testing.T) {
	comp := map[string]*forge.Entry{"/s/a/comp": {Path: "/s/a/comp"}}
	cases := []struct {
		name      string
		leaves    map[string]*forge.Entry
		paths     []string
		want      []string
		wantElems map[string][]string
	}{
		{
			name: "entries below a leaf become the topmost leaf",
			leaves: map[string]*forge.Entry{
				"/s/a/comp":     {Path: "/s/a/comp"},
				"/s/a/comp/fix": {Path: "/s/a/comp/fix"},
			},
			paths:     []string{"/s/a/comp/fix/main", "/s/a/comp/roto/v001", "/s/b", "/s/b/lit"},
			want:      []string{"/s/a/comp", "/s/b", "/s/b/lit"},
			wantElems: map[string][]string{"/s/a/comp": {"fix", "roto"}},
		},
		{
			name:      "an assigned leaf stays",
			leaves:    comp,
			paths:     []string{"/s/a/comp"},
			want:      []string{"/s/a/comp"},
			wantElems: map[string][]string{},
		},
		{
			name:      "an assigned leaf names no elements",
			leaves:    comp,
			paths:     []string{"/s/a/comp/roto", "/s/a/comp"},
			want:      []string{"/s/a/comp"},
			wantElems: map[string][]string{},
		},
		{
			name:      "an element is named once",
			leaves:    comp,
			paths:     []string{"/s/a/comp/roto/v001", "/s/a/comp/roto/v002"},
			want:      []string{"/s/a/comp"},
			wantElems: map[string][]string{"/s/a/comp": {"roto"}},
		},
		{
			name:      "nothing changes without leaves",
			leaves:    map[string]*forge.Entry{},
			paths:     []string{"/s/a/comp/roto", "/s/b"},
			want:      []string{"/s/a/comp/roto", "/s/b"},
			wantElems: map[string][]string{},
		},
	}
	for _, c := range cases {
		ents := make([]*forge.Entry, 0)
		for _, p := range c.paths {
			ents = append(ents, &forge.Entry{Path: p})
		}
		folded, elems := foldIntoLeaves(ents, c.leaves)
		got := make([]string, 0)
		for _, e := range folded {
			got = append(got, e.Path)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, got, c.want)
		}
		if !reflect.DeepEqual(elems, c.wantElems) {
			t.Fatalf("%s: elements: got %v, want %v", c.name, elems, c.wantElems)
		}
	}
}

func TestTaskSearchQuery(t *testing.T) {
	cases := []struct {
		opt  Options
		want string
	}{
		{
			opt:  Options{TaskStatusFilter: false, TaskStatuses: []string{"wip"}},
			want: "assignee=alice",
		},
		{
			opt:  Options{TaskStatusFilter: true},
			want: "assignee=alice",
		},
		{
			opt:  Options{TaskStatusFilter: true, TaskStatuses: []string{"wip", "retake"}},
			want: "assignee=alice status=wip,retake",
		},
		{
			// the empty status, for a task without one.
			opt:  Options{TaskStatusFilter: true, TaskStatuses: []string{"", "wip"}},
			want: "assignee=alice status=,wip",
		},
	}
	for _, c := range cases {
		got := taskSearchQuery("alice", c.opt)
		if got != c.want {
			t.Fatalf("opt %+v: got %q, want %q", c.opt, got, c.want)
		}
	}
}

func TestIsEndStatus(t *testing.T) {
	cases := []struct {
		endStatuses string
		status      string
		want        bool
	}{
		{endStatuses: "done omit", status: "done", want: true},
		{endStatuses: "done omit", status: "omit", want: true},
		{endStatuses: "done omit", status: "wip", want: false},
		{endStatuses: "done omit", status: "", want: false},
		{endStatuses: "", status: "", want: false},
		// "_" stands for the empty status.
		{endStatuses: "_ done", status: "", want: true},
		{endStatuses: "_ done", status: "_", want: false},
	}
	for _, c := range cases {
		got := isEndStatus(c.endStatuses, c.status)
		if got != c.want {
			t.Fatalf("end statuses %q, status %q: got %v, want %v", c.endStatuses, c.status, got, c.want)
		}
	}
}

func TestPathDepth(t *testing.T) {
	cases := map[string]int{
		"/":                0,
		"/s":               1,
		"/s/shot":          2,
		"/s/shot/sq01":     3,
		"/s/shot/sq01/010": 4,
	}
	for pth, want := range cases {
		got := pathDepth(pth)
		if got != want {
			t.Fatalf("path %q: got %d, want %d", pth, got, want)
		}
	}
}

func TestTasksUnder(t *testing.T) {
	tasks := entries("/s1/asset/chr/hero/mdl", "/s1/shot/sq01/010/comp", "/s1/shot/sq01/020/lit", "/s2/shot/sq02/010/comp")
	cases := []struct {
		dir  string
		want []string
	}{
		{dir: "/", want: []string{"/s1/asset/chr/hero/mdl", "/s1/shot/sq01/010/comp", "/s1/shot/sq01/020/lit", "/s2/shot/sq02/010/comp"}},
		{dir: "/s1/shot", want: []string{"/s1/shot/sq01/010/comp", "/s1/shot/sq01/020/lit"}},
		{dir: "/s1/sh", want: []string{}},
		{dir: "/s3", want: []string{}},
	}
	for _, c := range cases {
		got := entryPaths(tasksUnder(c.dir, tasks))
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("dir %q: got %v, want %v", c.dir, got, c.want)
		}
	}
}

func entries(paths ...string) []*forge.Entry {
	ents := make([]*forge.Entry, 0, len(paths))
	for _, p := range paths {
		ents = append(ents, &forge.Entry{Path: p})
	}
	return ents
}

func entryPaths(ents []*forge.Entry) []string {
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		paths = append(paths, e.Path)
	}
	return paths
}

func TestAncestorPaths(t *testing.T) {
	cases := []struct {
		path string
		want []string
	}{
		{"/s/a/comp", []string{"/s/a", "/s"}},
		{"/s", []string{}},
		{"/", []string{}},
	}
	for _, c := range cases {
		got := ancestorPaths(c.path)
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s: got %v, want %v", c.path, got, c.want)
		}
	}
}

func TestAncestorLeafQueries(t *testing.T) {
	ents := []*forge.Entry{
		{Path: "/s/a/comp/roto/v001"},
		{Path: "/s/a/comp/roto/v002"},
		{Path: "/s/a/lit"},
	}
	got := ancestorLeafQueries(ents, "part")
	// ancestors only, each once: "/s/a/lit" and the versions are not asked.
	want := []string{"type=part path=/s,/s/a,/s/a/comp,/s/a/comp/roto"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAncestorLeafQueriesInChunks(t *testing.T) {
	// one more parent than a search can hold.
	n := maxPathsPerSearch + 1
	ents := make([]*forge.Entry, 0, n)
	for i := range n {
		ents = append(ents, &forge.Entry{Path: fmt.Sprintf("/p%04d/main", i)})
	}
	got := ancestorLeafQueries(ents, "part")
	if len(got) != 2 {
		t.Fatalf("got %d queries, want 2", len(got))
	}
	want := fmt.Sprintf("type=part path=/p%04d", n-1)
	if got[1] != want {
		t.Fatalf("last query: got %v, want %v", got[1], want)
	}
	if strings.Count(got[0], ",") != maxPathsPerSearch-1 {
		t.Fatalf("first query: got %d paths, want %d", strings.Count(got[0], ",")+1, maxPathsPerSearch)
	}
}
