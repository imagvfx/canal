package main

import (
	"reflect"
	"testing"

	"github.com/imagvfx/forge"
)

func TestFoldIntoLeaves(t *testing.T) {
	leaves := map[string]*forge.Entry{
		"/s/a/comp":     {Path: "/s/a/comp"},
		"/s/a/comp/fix": {Path: "/s/a/comp/fix"},
	}
	ents := []*forge.Entry{
		{Path: "/s/a/comp/fix/main"},
		{Path: "/s/a/comp/fx/v001"},
		{Path: "/s/b"},
		{Path: "/s/b/lit"},
	}
	folded, elems := foldIntoLeaves(ents, leaves)
	got := make([]string, 0)
	for _, e := range folded {
		got = append(got, e.Path)
	}
	want := []string{"/s/a/comp", "/s/b", "/s/b/lit"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	wantElems := map[string][]string{"/s/a/comp": {"fix", "fx"}}
	if !reflect.DeepEqual(elems, wantElems) {
		t.Fatalf("elements: got %v, want %v", elems, wantElems)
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
	}
	for _, c := range cases {
		got := taskSearchQuery("alice", c.opt)
		if got != c.want {
			t.Fatalf("opt %+v: got %q, want %q", c.opt, got, c.want)
		}
	}
}

func TestIsValidTaskGroupBy(t *testing.T) {
	valid := []string{"", "show", "category", "group"}
	for _, g := range valid {
		if !isValidTaskGroupBy(g) {
			t.Fatalf("expected %q to be valid", g)
		}
	}
	invalid := []string{"unit", "part", "shot", "asset", "other"}
	for _, g := range invalid {
		if isValidTaskGroupBy(g) {
			t.Fatalf("expected %q to be invalid", g)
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

func TestTaskTreeHelpers(t *testing.T) {
	tasks := []*forge.Entry{
		{Path: "/s1/asset/chr/hero/mdl"},
		{Path: "/s1/shot/sq01/010/comp"},
		{Path: "/s1/shot/sq01/020/lit"},
		{Path: "/s2/shot/sq02/010/comp"},
	}
	gotShows := childTaskPaths(tasks, "/")
	wantShows := []string{"/s1", "/s2"}
	if !reflect.DeepEqual(gotShows, wantShows) {
		t.Fatalf("shows: got %v, want %v", gotShows, wantShows)
	}
	gotCategs := childTaskPaths(tasks, "/s1")
	wantCategs := []string{"/s1/asset", "/s1/shot"}
	if !reflect.DeepEqual(gotCategs, wantCategs) {
		t.Fatalf("categories: got %v, want %v", gotCategs, wantCategs)
	}
	under := tasksUnder(tasks, "/s1/shot")
	gotUnder := make([]string, 0, len(under))
	for _, e := range under {
		gotUnder = append(gotUnder, e.Path)
	}
	wantUnder := []string{"/s1/shot/sq01/010/comp", "/s1/shot/sq01/020/lit"}
	if !reflect.DeepEqual(gotUnder, wantUnder) {
		t.Fatalf("under: got %v, want %v", gotUnder, wantUnder)
	}
	children := []*forge.Entry{{Path: "/s2"}, {Path: "/s3"}, {Path: "/s1"}}
	kept := filterChildTaskEntries(children, tasks, "/")
	gotKept := make([]string, 0, len(kept))
	for _, e := range kept {
		gotKept = append(gotKept, e.Path)
	}
	wantKept := []string{"/s2", "/s1"}
	if !reflect.DeepEqual(gotKept, wantKept) {
		t.Fatalf("filtered children: got %v, want %v", gotKept, wantKept)
	}
}
