package main

import (
	"slices"
	"strings"

	"github.com/imagvfx/forge"
)

// maxPathsPerSearch limits paths in one query, as forge limits variables in SQL.
const maxPathsPerSearch = 500

// ReloadTasks searches entries assigned to the logged in user from the whole tree.
// Entries below a leaf entry are replaced with the leaf, as the app cannot go deeper.
func (a *App) ReloadTasks() error {
	ents, err := searchEntries(a.host, a.session, "assignee="+a.user)
	if err != nil {
		return err
	}
	ents = slices.DeleteFunc(ents, func(e *forge.Entry) bool { return e.Archived })
	leaves, err := a.ancestorLeaves(ents)
	if err != nil {
		return err
	}
	ents, elems := foldIntoLeaves(ents, leaves)
	slices.SortFunc(ents, func(a, b *forge.Entry) int { return strings.Compare(a.Path, b.Path) })
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		paths = append(paths, e.Path)
	}
	a.tasks = ents
	a.state.TaskPaths = paths
	a.state.TaskElements = elems
	return nil
}

// ancestorLeaves finds the leaf type entries among the ancestors of the given entries.
// An entry can be assigned below a leaf, where the app cannot go, so it is listed as that leaf.
// Paths alone do not tell which ancestor is a leaf, so the host is asked.
func (a *App) ancestorLeaves(ents []*forge.Entry) (map[string]*forge.Entry, error) {
	leaves := make(map[string]*forge.Entry)
	for _, query := range ancestorLeafQueries(ents, a.config.LeafEntryType) {
		found, err := searchEntries(a.host, a.session, query)
		if err != nil {
			return nil, err
		}
		for _, e := range found {
			leaves[e.Path] = e
		}
	}
	return leaves, nil
}

// ancestorLeafQueries returns the searches for the leaf type entries among the ancestors of the given entries.
// Each ancestor is asked once, and the paths are split so that one search holds maxPathsPerSearch at most.
func ancestorLeafQueries(ents []*forge.Entry, leafType string) []string {
	paths := make([]string, 0)
	for _, e := range ents {
		paths = append(paths, ancestorPaths(e.Path)...)
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	queries := make([]string, 0)
	for chunk := range slices.Chunk(paths, maxPathsPerSearch) {
		queries = append(queries, "type="+leafType+" path="+strings.Join(chunk, ","))
	}
	return queries
}

// foldIntoLeaves replaces the entries below a leaf with the topmost leaf above them,
// so the list holds only entries the app can go to, each once.
// It also returns the names of the elements the replaced entries belong to, by leaf path.
// An element is a direct child of a leaf.
// A leaf that is assigned itself gets no element names, as the whole leaf is the user's.
func foldIntoLeaves(ents []*forge.Entry, leaves map[string]*forge.Entry) ([]*forge.Entry, map[string][]string) {
	folded := make([]*forge.Entry, 0, len(ents))
	elems := make(map[string][]string)
	added := make(map[string]bool)
	own := make(map[string]bool)
	for _, e := range ents {
		orig := e.Path
		for _, p := range ancestorPaths(orig) {
			if leaves[p] != nil {
				e = leaves[p]
			}
		}
		if e.Path == orig {
			own[orig] = true
		}
		if e.Path != orig {
			elem, _, _ := strings.Cut(strings.TrimPrefix(orig, e.Path+"/"), "/")
			if !slices.Contains(elems[e.Path], elem) {
				elems[e.Path] = append(elems[e.Path], elem)
			}
		}
		if added[e.Path] {
			continue
		}
		added[e.Path] = true
		folded = append(folded, e)
	}
	for p := range own {
		delete(elems, p)
	}
	return folded, elems
}

// ancestorPaths returns ancestors of a path from the closest one, without the root.
func ancestorPaths(pth string) []string {
	paths := make([]string, 0)
	for {
		i := strings.LastIndex(pth, "/")
		if i <= 0 {
			return paths
		}
		pth = pth[:i]
		paths = append(paths, pth)
	}
}
