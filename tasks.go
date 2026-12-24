package main

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/imagvfx/forge"
)

// forge가 SQL의 변수 개수를 제한하므로, maxPathsPerSearch는 한 쿼리에 들어가는 경로 수를 제한한다.
const maxPathsPerSearch = 500

// ReloadTasks는 로그인한 사용자에게 할당된 항목을 트리 전체에서 찾는다.
// 앱이 더 깊이 들어갈 수 없으므로, 리프 항목 아래의 항목은 그 리프로 바꾼다.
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

// taskSearchQuery는 사용자의 태스크를 찾는 검색 쿼리를 만든다.
func taskSearchQuery(user string, opt Options) string {
	query := "assignee=" + user
	if opt.TaskStatusFilter && len(opt.TaskStatuses) != 0 {
		query += " status=" + strings.Join(opt.TaskStatuses, ",")
	}
	return query
}

// SetTaskStatusFilter는 태스크의 상태 필터를 켜거나 끄고, 다음 실행을 위해 기억한다.
func (a *App) SetTaskStatusFilter(on bool) error {
	a.state.Options.TaskStatusFilter = on
	a.tasks = nil
	value, err := json.Marshal(on)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_status_filter", string(value))
}

// SetTaskStatuses는 보여줄 태스크의 상태들을 정하고, 다음 실행을 위해 기억한다.
func (a *App) SetTaskStatuses(stats []string) error {
	a.state.Options.TaskStatuses = stats
	a.tasks = nil
	value, err := json.Marshal(stats)
	if err != nil {
		return err
	}
	return setUserData(a.host, a.session, a.user, "options.task_statuses", string(value))
}

// taskGroupDepths는 태스크를 묶을 수 있는 각 단계의 경로 깊이를 담는다.
var taskGroupDepths = map[string]int{
	"show":     1,
	"category": 2,
	"group":    3,
}

// SetTaskGroupBy는 태스크를 경로의 어느 단계로 묶을지 정하고, 다음 실행을 위해 기억한다.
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

// taskEntriesAt은 my tasks가 켜져 있을 때 path에 나열할 항목들을 반환한다.
// 태스크와 묶는 방식은 인수가 아니라 앱에서 가져온다.
//
// 예:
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
	return tasksUnder(path, a.tasks), nil
}

// EntriesAt은 path의 폴더가 나열하는 항목들을 반환한다.
// my tasks가 켜져 있으면 태스크들이고, 아니면 path의 자식들이다.
func (a *App) EntriesAt(path string) ([]*forge.Entry, error) {
	if a.state.Options.AssignedOnly {
		return a.taskEntriesAt(path)
	}
	return a.ListAllEntries(path)
}

// pathDepth는 경로에 들어 있는 이름의 개수를 반환한다.
//
// 예:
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

// tasksUnder는 dir 아래의 태스크들을 깊이에 상관없이 반환한다.
//
// 예:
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

// PossibleTaskStatuses는 리프 항목이 가질 수 있는 상태 이름들을 반환한다.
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
	// 고른 상태가 호스트에서 사라졌을 수 있다. 사용자가 끌 수 있도록 남겨 둔다.
	for _, s := range a.state.Options.TaskStatuses {
		if !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	return names
}

// TaskStatusColor는 리프 항목의 상태 색을 반환한다.
func (a *App) TaskStatusColor(stat string) string {
	return a.StatusColor(a.config.LeafEntryType, stat)
}

// ancestorLeaves는 주어진 항목들의 조상 중에서 리프 타입 항목을 찾는다.
// 항목은 앱이 갈 수 없는 리프 아래에도 할당될 수 있어서, 그 리프로 나열한다.
// 경로만으로는 어느 조상이 리프인지 알 수 없어서 호스트에 묻는다.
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

// ancestorLeafQueries는 주어진 항목들의 조상 중에서 리프 타입 항목을 찾는 검색들을 반환한다.
// 조상마다 한 번만 묻고, 한 검색에 경로가 maxPathsPerSearch개를 넘지 않게 나눈다.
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

// foldIntoLeaves는 리프 아래의 항목을 그 위의 가장 높은 리프로 바꾼다.
// 그래서 목록에는 앱이 갈 수 있는 항목만 한 번씩 남는다.
// 바뀐 항목들이 속한 요소의 이름도 리프 경로별로 반환한다.
// 요소는 리프의 바로 아래 자식이다.
// 리프 자체가 할당되었으면 리프 전체가 사용자의 것이므로 요소 이름을 주지 않는다.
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

// ancestorPaths는 경로의 조상들을 가까운 것부터, 루트는 빼고 반환한다.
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
