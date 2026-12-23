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
