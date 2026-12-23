package main

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/imagvfx/forge"
)

// maxPathsPerSearch limits paths in one query, as forge limits variables in SQL.
const maxPathsPerSearch = 500

// ReloadTasks searches entries assigned to the logged in user from the whole tree.
// Entries below a leaf entry are replaced with the leaf, as the app cannot go deeper.
func (a *App) ReloadTasks() error {
	query := taskSearchQuery(a.user, a.state.Options)
	ents, err := searchEntries(a.host, a.session, query)
	if err != nil {
		return err
	}
	ents = slices.DeleteFunc(ents, func(e *forge.Entry) bool { return e.Archived })
	leaves, err := a.leafAncestors(ents)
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

// taskSearchQuery builds the search query for a user's tasks.
func taskSearchQuery(user string, opt Options) string {
	query := "assignee=" + user
	if opt.TaskStatusFilter && len(opt.TaskStatuses) != 0 {
		query += " status=" + strings.Join(opt.TaskStatuses, ",")
	}
	return query
}

// SetTaskStatusFilter enables or disables status filtering for tasks, and remembers it for the next run.
func (a *App) SetTaskStatusFilter(on bool) error {
	a.state.Options.TaskStatusFilter = on
	a.tasks = nil
	value, err := json.Marshal(on)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_status_filter", string(value))
}

// SetTaskStatuses sets statuses of tasks to show, and remembers them for the next run.
func (a *App) SetTaskStatuses(stats []string) error {
	a.state.Options.TaskStatuses = stats
	a.tasks = nil
	value, err := json.Marshal(stats)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_statuses", string(value))
}

// isValidTaskGroupBy reports whether groupBy is a supported task grouping level.
func isValidTaskGroupBy(groupBy string) bool {
	switch groupBy {
	case "", "show", "category", "group":
		return true
	default:
		return false
	}
}

// SetTaskGroupBy sets how tasks are grouped by path, and remembers it for the next run.
func (a *App) SetTaskGroupBy(groupBy string) error {
	if !isValidTaskGroupBy(groupBy) {
		groupBy = ""
	}
	a.state.Options.TaskGroupBy = groupBy
	value, err := json.Marshal(groupBy)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_group_by", string(value))
}

// taskEntriesAt returns entries to show at path when viewing tasks.
// Above the grouping depth it returns direct children that contain tasks.
// At or below the grouping depth it returns tasks under path.
func (a *App) taskEntriesAt(path string) ([]*forge.Entry, error) {
	if a.tasks == nil {
		err := a.ReloadTasks()
		if err != nil {
			return nil, err
		}
	}
	groupDepth := taskGroupDepth(a.state.Options.TaskGroupBy)
	curDepth := pathDepth(path)
	if curDepth < groupDepth {
		children, err := a.ListAllEntries(path)
		if err != nil {
			return nil, err
		}
		return filterChildTaskEntries(children, a.tasks, path), nil
	}
	return tasksUnder(a.tasks, path), nil
}

// taskGroupDepth returns the path depth for a task grouping level.
func taskGroupDepth(groupBy string) int {
	switch groupBy {
	case "show":
		return 1
	case "category":
		return 2
	case "group":
		return 3
	default:
		return 0
	}
}

// pathDepth returns the number of path segments, or 0 for the root.
func pathDepth(pth string) int {
	trimmed := strings.Trim(pth, "/")
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, "/") + 1
}

// tasksUnder returns tasks located strictly below dir.
func tasksUnder(tasks []*forge.Entry, dir string) []*forge.Entry {
	prefix := dir + "/"
	if dir == "/" {
		prefix = "/"
	}
	under := make([]*forge.Entry, 0)
	for _, t := range tasks {
		if strings.HasPrefix(t.Path, prefix) && t.Path != dir {
			under = append(under, t)
		}
	}
	return under
}

// childTaskPaths returns sorted unique direct child paths of dir that lead to tasks.
func childTaskPaths(tasks []*forge.Entry, dir string) []string {
	prefix := dir + "/"
	if dir == "/" {
		prefix = "/"
	}
	paths := make([]string, 0)
	for _, t := range tasks {
		if !strings.HasPrefix(t.Path, prefix) {
			continue
		}
		rest := strings.TrimPrefix(t.Path, prefix)
		child, _, _ := strings.Cut(rest, "/")
		if child != "" {
			paths = append(paths, prefix+child)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

// filterChildTaskEntries keeps direct children of dir that lead to a task.
func filterChildTaskEntries(children, tasks []*forge.Entry, dir string) []*forge.Entry {
	want := make(map[string]bool)
	for _, p := range childTaskPaths(tasks, dir) {
		want[p] = true
	}
	kept := make([]*forge.Entry, 0, len(want))
	for _, c := range children {
		if want[c.Path] {
			kept = append(kept, c)
		}
	}
	return kept
}

// PossibleTaskStatuses returns status names that a leaf entry can have.
func (a *App) PossibleTaskStatuses() []string {
	names := make([]string, 0)
	possible := a.Global(a.config.LeafEntryType, "possible_status")
	if possible != nil {
		for _, s := range strings.Fields(possible.Value) {
			name, _, _ := strings.Cut(s, ":")
			if name != "" {
				names = append(names, name)
			}
		}
	}
	// A picked status may be gone from the host, keep it so user can turn it off.
	for _, s := range a.state.Options.TaskStatuses {
		if !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	return names
}

// TaskStatusColor returns the color of a status of a leaf entry.
func (a *App) TaskStatusColor(stat string) string {
	return a.StatusColor(a.config.LeafEntryType, stat)
}

// leafAncestors finds leaf type entries above the given entries.
func (a *App) leafAncestors(ents []*forge.Entry) (map[string]*forge.Entry, error) {
	paths := make([]string, 0)
	for _, e := range ents {
		paths = append(paths, ancestorPaths(e.Path)...)
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	leaves := make(map[string]*forge.Entry)
	for chunk := range slices.Chunk(paths, maxPathsPerSearch) {
		query := "type=" + a.config.LeafEntryType + " path=" + strings.Join(chunk, ",")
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

// foldIntoLeaves replaces entries below a leaf with the topmost leaf above them.
// It also returns names of the replaced elements, the direct children of a leaf, by leaf path.
func foldIntoLeaves(ents []*forge.Entry, leaves map[string]*forge.Entry) ([]*forge.Entry, map[string][]string) {
	folded := make([]*forge.Entry, 0, len(ents))
	elems := make(map[string][]string)
	added := make(map[string]bool)
	for _, e := range ents {
		orig := e.Path
		for _, p := range ancestorPaths(orig) {
			if leaves[p] != nil {
				e = leaves[p]
			}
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
