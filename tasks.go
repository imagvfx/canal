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

// isEndStatus reports whether status is one of endStatuses, the value of the "end_status" global.
// The names are separated by spaces, and "_" stands for the empty status.
func isEndStatus(endStatuses, status string) bool {
	for _, s := range strings.Fields(endStatuses) {
		if s == "_" {
			s = ""
		}
		if s == status {
			return true
		}
	}
	return false
}

// taskGroupDepths holds the path depth of each level the tasks can be grouped by.
var taskGroupDepths = map[string]int{
	"show":     1,
	"category": 2,
	"group":    3,
}

// SetTaskGroupBy sets how tasks are grouped by path, and remembers it for the next run.
func (a *App) SetTaskGroupBy(groupBy string) error {
	if taskGroupDepths[groupBy] == 0 {
		groupBy = ""
	}
	a.state.Options.TaskGroupBy = groupBy
	value, err := json.Marshal(groupBy)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_group_by", string(value))
}

// SetTaskSort sets the sort property of tasks, and remembers it for the next run.
// The property comes with its direction, like "+due" or "-due".
// A direction alone, "+" or "-", sorts them by path, and so does an empty one.
func (a *App) SetTaskSort(prop string) error {
	a.state.Options.TaskSort = prop
	value, err := json.Marshal(prop)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_sort", string(value))
}

// TaskSortProperties returns the properties tasks can be sorted by.
func (a *App) TaskSortProperties() []string {
	filter := a.Global(a.config.LeafEntryType, "property_filter")
	if filter == nil {
		return []string{}
	}
	return strings.Fields(filter.Value)
}

// taskEntriesAt returns the entries to list at path while my tasks is on.
// The tasks, the grouping, and the sorting come from the app, not from the arguments.
//
// Example:
//
//	for a.tasks =
//		[/s1/shot/sq01/010/comp, /s2/shot/sq02/010/comp]
//
//	when a.state.Options.TaskGroupBy = ""
//		taskEntriesAt("/")         -> [/s1/shot/sq01/010/comp, /s2/shot/sq02/010/comp]
//		taskEntriesAt("/s1")       -> [/s1/shot/sq01/010/comp]
//
//	when a.state.Options.TaskGroupBy = "category"
//		taskEntriesAt("/")         -> [/s1, /s2]
//		taskEntriesAt("/s1")       -> [/s1/shot]
//		taskEntriesAt("/s1/shot")  -> [/s1/shot/sq01/010/comp]
func (a *App) taskEntriesAt(path string) ([]*forge.Entry, error) {
	if a.tasks == nil {
		err := a.ReloadTasks()
		if err != nil {
			return nil, err
		}
	}
	if pathDepth(path) < taskGroupDepths[a.state.Options.TaskGroupBy] {
		children, err := a.ListAllEntries(path)
		if err != nil {
			return nil, err
		}
		folders := make([]*forge.Entry, 0)
		for _, c := range children {
			under := tasksUnder(c.Path, a.tasks)
			if len(under) > 0 {
				folders = append(folders, c)
			}
		}
		return folders, nil
	}
	tasks := tasksUnder(path, a.tasks)
	taskSort := map[string]string{a.config.LeafEntryType: a.state.Options.TaskSort}
	sortEntries(tasks, a.makeEntrySorters(taskSort))
	return tasks, nil
}

// EntriesAt returns the entries a folder at path lists.
// They are the tasks while my tasks is on, and the children of path otherwise.
func (a *App) EntriesAt(path string) ([]*forge.Entry, error) {
	if a.state.Options.AssignedOnly {
		return a.taskEntriesAt(path)
	}
	return a.ListAllEntries(path)
}

// pathDepth returns the number of names in a path.
//
// Example:
//
//	pathDepth("/")         -> 0
//	pathDepth("/s1")       -> 1
//	pathDepth("/s1/shot")  -> 2
func pathDepth(pth string) int {
	trimmed := strings.Trim(pth, "/")
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, "/") + 1
}

// tasksUnder returns the tasks below dir, at any depth.
//
// Example:
//
//	for tasks =
//		[/s1/shot/sq01/010/comp, /s2/shot/sq02/010/comp]
//
//	tasksUnder("/", tasks)         -> [/s1/shot/sq01/010/comp, /s2/shot/sq02/010/comp]
//	tasksUnder("/s1/shot", tasks)  -> [/s1/shot/sq01/010/comp]
//	tasksUnder("/s3", tasks)       -> []
func tasksUnder(dir string, tasks []*forge.Entry) []*forge.Entry {
	prefix := dir + "/"
	if dir == "/" {
		prefix = "/"
	}
	under := make([]*forge.Entry, 0)
	for _, t := range tasks {
		if strings.HasPrefix(t.Path, prefix) {
			under = append(under, t)
		}
	}
	return under
}

// PossibleTaskStatuses returns status names that a leaf entry can have.
// The empty one comes first, for an entry without status.
func (a *App) PossibleTaskStatuses() []string {
	names := []string{""}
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
