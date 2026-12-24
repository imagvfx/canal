package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/imagvfx/forge"
	wails "github.com/wailsapp/wails/v2/pkg/runtime"
)

type ElemNotExistError struct {
	elem string
}

func (e *ElemNotExistError) Error() string {
	return fmt.Sprintf("element does not exist: %s", e.elem)
}

// App 구조체
type App struct {
	ctx     context.Context
	config  *Config
	host    string
	user    string
	session string
	program map[string]*Program
	state   *State
	// cachedEnvs를 고치기 전에 cacheLock을 잡는다
	cacheLock     sync.Mutex
	cachedEnvs    map[string][]string
	globalLock    sync.Mutex
	global        map[string]map[string]*forge.Global
	thumbnail     map[string]string
	thumbnailLock sync.Mutex
	loginLock     sync.Mutex
	loginCancel   context.CancelFunc
	history       []string
	historyIdx    int
	tasks         []*forge.Entry
	loadedEntries []*forge.Entry
	entrySorters  map[string]Sorter
}

// NewApp은 새 App 구조체를 만든다
func NewApp(cfg *Config) *App {
	program := make(map[string]*Program)
	for _, pg := range cfg.Programs {
		program[pg.Name] = pg
	}
	thumbnail := make(map[string]string)
	return &App{
		config:    cfg,
		host:      cfg.Host,
		program:   program,
		thumbnail: thumbnail,
	}
}

// startup은 앱이 시작할 때 불린다.
// 런타임 메서드를 부를 수 있도록 컨텍스트를 저장해 둔다
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// Prepare는 앱 gui의 시작을 준비한다.
// startup과 비슷하지만, 에러를 반환하는 함수들을 위해
// 따로 메서드가 필요하다.
func (a *App) Prepare() error {
	err := a.readSession()
	if err != nil {
		return fmt.Errorf("read session: %v", err)
	}
	err = a.afterLogin()
	if err != nil {
		return err
	}
	return nil
}

// ReloadBase는 앱에 필요한 기본 정보를 호스트에서 다시 불러온다.
func (a *App) ReloadBase(force bool) error {
	if !force && a.state.baseLoaded {
		return nil
	}
	var err error
	a.state.baseLoaded = false
	if a.session == "" {
		return nil
	}
	a.state.Host = a.host
	if a.state.User == nil {
		a.state.User, err = getSessionUser(a.host, a.session)
		if err != nil {
			// 세션이 만료되었을 수 있다. 세션을 지우고 다시 시도한다.
			err := a.removeSession()
			if err != nil {
				return err
			}
			a.state.User, err = getSessionUser(a.host, a.session)
			if err != nil {
				return err
			}
			return fmt.Errorf("session user: %v", err)
		}
	}
	progs := make([]string, 0, len(a.program))
	for _, p := range a.program {
		progs = append(progs, p.Name)
	}
	sort.Strings(progs)
	a.state.Programs = progs
	var globalsErr error
	var settingErr error
	var dataErr error
	var tasksErr error
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		globalsErr = a.ReloadGlobals()
	}()
	go func() {
		defer wg.Done()
		settingErr = a.ReloadUserSetting()
	}()
	go func() {
		defer wg.Done()
		dataErr = a.ReloadUserData()
		if dataErr != nil {
			return
		}
		// 태스크는 사용자 데이터의 옵션에 따라 달라진다.
		tasksErr = a.ReloadTasks()
	}()
	wg.Wait()
	if globalsErr != nil {
		return fmt.Errorf("globals: %v", globalsErr)
	}
	if settingErr != nil {
		return fmt.Errorf("user setting: %v", settingErr)
	}
	if dataErr != nil {
		return fmt.Errorf("user data: %v", dataErr)
	}
	if tasksErr != nil {
		return fmt.Errorf("tasks: %v", tasksErr)
	}
	a.state.baseLoaded = true
	return nil
}

// GetEntry는 호스트에서 항목 정보를 가져온다.
func (a *App) GetEntry(path string) (*forge.Entry, error) {
	ent, err := getEntry(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	return ent, nil
}

// findThumbPath는 불러온 상태에서 path의 썸네일을 가진 항목의 경로를 반환한다.
// path가 불러온 상태에 없으면 두 번째 반환값이 false다.
func (a *App) findThumbPath(path string) (string, bool) {
	curEntry := a.state.Entry
	curEntries := a.loadedEntries
	curParents := a.state.ParentEntries
	if curEntry != nil && curEntry.Path == path {
		if curEntry.HasThumbnail {
			return curEntry.Path, true
		}
		for i := len(curParents) - 1; i >= 0; i-- {
			if curParents[i].HasThumbnail {
				return curParents[i].Path, true
			}
		}
		return "", true
	}
	for _, e := range curEntries {
		if e.Path != path {
			continue
		}
		if e.HasThumbnail {
			return e.Path, true
		}
		if curEntry != nil && curEntry.HasThumbnail {
			return curEntry.Path, true
		}
		for i := len(curParents) - 1; i >= 0; i-- {
			if curParents[i].HasThumbnail {
				return curParents[i].Path, true
			}
		}
		return "", true
	}
	return "", false
}

// GetThumbnail은 항목의 썸네일을, 없으면 썸네일이 있는 가장 가까운
// 부모의 썸네일을 data url로 반환한다.
func (a *App) GetThumbnail(path string) (string, error) {
	a.thumbnailLock.Lock()
	thumb := a.thumbnail[path]
	a.thumbnailLock.Unlock()
	if thumb != "" {
		return thumb, nil
	}
	thumbPath, ok := a.findThumbPath(path)
	if !ok {
		ent, err := a.GetEntry(path)
		if err != nil {
			return "", err
		}
		if ent.HasThumbnail {
			thumbPath = ent.Path
		} else {
			parents, err := a.ParentEntries(path)
			if err != nil {
				return "", err
			}
			for i := len(parents) - 1; i >= 0; i-- {
				if parents[i].HasThumbnail {
					thumbPath = parents[i].Path
					break
				}
			}
		}
	}
	if thumbPath == "" {
		return "", fmt.Errorf("couldn't find thumbnail: %v", path)
	}
	a.thumbnailLock.Lock()
	thumb = a.thumbnail[thumbPath]
	if thumb != "" {
		a.thumbnail[path] = thumb
		a.thumbnailLock.Unlock()
		return thumb, nil
	}
	a.thumbnailLock.Unlock()
	data, err := getThumbnail(a.host, a.session, thumbPath)
	if err != nil {
		return "", err
	}
	thumb = "data:" + http.DetectContentType(data) + ";base64," + base64.StdEncoding.EncodeToString(data)
	a.thumbnailLock.Lock()
	a.thumbnail[thumbPath] = thumb
	a.thumbnail[path] = thumb
	a.thumbnailLock.Unlock()
	return thumb, nil
}

// ReloadGlobals는 모든 기본 항목 타입의 전역 설정을 병렬로 불러온다.
func (a *App) ReloadGlobals() error {
	types, err := getBaseEntryTypes(a.host, a.session)
	if err != nil {
		return fmt.Errorf("get entry types: %v", err)
	}
	results := make([][]*forge.Global, len(types))
	errs := make([]error, len(types))
	var wg sync.WaitGroup
	for i, t := range types {
		wg.Add(1)
		go func(idx int, typ string) {
			defer wg.Done()
			results[idx], errs[idx] = getGlobals(a.host, a.session, typ)
		}(i, t)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return fmt.Errorf("get globals: %v", e)
		}
	}
	globalMap := make(map[string]map[string]*forge.Global, len(types))
	for i, t := range types {
		global := make(map[string]*forge.Global, len(results[i]))
		for _, g := range results[i] {
			global[g.Name] = g
		}
		globalMap[t] = global
	}
	a.globalLock.Lock()
	a.global = globalMap
	a.globalLock.Unlock()
	return nil
}

func (a *App) Global(entType, name string) *forge.Global {
	a.globalLock.Lock()
	defer a.globalLock.Unlock()
	global := a.global[entType]
	if global == nil {
		return nil
	}
	return global[name]
}

func (a *App) SortEntryProperties(entProps []string, entType string) []string {
	filter := a.Global(entType, "property_filter")
	if filter == nil {
		return entProps
	}
	order := make(map[string]int)
	filterProps := strings.Fields(filter.Value)
	for i, p := range filterProps {
		order[p] = i
	}
	sort.Slice(entProps, func(i, j int) bool {
		ip := entProps[i]
		jp := entProps[j]
		io, ok := order[ip]
		if !ok {
			io = len(entProps)
		}
		jo, ok := order[jp]
		if !ok {
			jo = len(entProps)
		}
		if io == jo {
			return ip < jp
		}
		return io < jo
	})
	return entProps
}

func (a *App) StatusColor(entType, stat string) string {
	possibleStatus := a.Global(entType, "possible_status")
	if possibleStatus == nil {
		return ""
	}
	stats := strings.Split(possibleStatus.Value, " ")
	for _, s := range stats {
		toks := strings.Split(s, ":")
		if len(toks) != 2 {
			continue
		}
		name := strings.TrimSpace(toks[0])
		color := strings.TrimSpace(toks[1])
		if name == stat {
			return color
		}
	}
	return ""
}

type State struct {
	// Loaded는 마지막 ReloadBase가 성공했는지를 나타낸다.
	baseLoaded     bool
	Host           string
	User           *forge.User
	Programs       []string
	LegacyPrograms []string
	ProgramsInUse  []string
	RecentPaths    []string
	Path           string
	AtLeaf         bool
	Entries        []*forge.Entry
	Elements       []*Elem
	Entry          *forge.Entry
	ParentEntries  []*forge.Entry
	Dir            string
	DirExists      bool
	TaskPaths      []string
	// TaskElements는 할당된 요소의 이름들을 태스크 경로별로 담는다.
	TaskElements      map[string][]string
	Options           Options
	ExposedProperties map[string][]string
}

func (a *App) State() *State {
	return a.state
}

func (a *App) newState() *State {
	return &State{
		Host:              a.host,
		Path:              "",
		Programs:          make([]string, 0),
		LegacyPrograms:    make([]string, 0),
		ProgramsInUse:     make([]string, 0),
		RecentPaths:       make([]string, 0),
		Entries:           make([]*forge.Entry, 0),
		Elements:          make([]*Elem, 0),
		ParentEntries:     make([]*forge.Entry, 0),
		Options:           Options{TaskStatuses: make([]string, 0)},
		TaskPaths:         make([]string, 0),
		TaskElements:      make(map[string][]string),
		ExposedProperties: make(map[string][]string),
	}
}

// findLoadedEntry는 현재 상태에 있으면 항목과 그 부모들을 반환한다.
func (a *App) findLoadedEntry(pth string) (*forge.Entry, []*forge.Entry) {
	for _, e := range a.loadedEntries {
		if e.Path == pth {
			parents := make([]*forge.Entry, 0, len(a.state.ParentEntries)+1)
			parents = append(parents, a.state.ParentEntries...)
			if a.state.Entry != nil {
				parents = append(parents, a.state.Entry)
			}
			return e, parents
		}
	}
	for i, e := range a.state.ParentEntries {
		if e.Path == pth {
			parents := make([]*forge.Entry, i)
			copy(parents, a.state.ParentEntries[:i])
			return e, parents
		}
	}
	return nil, nil
}

// GoTo는 경로로 간다.
func (a *App) GoTo(pth string) error {
	if pth == "" {
		return fmt.Errorf("please specify path to go")
	}
	if pth != "/" && strings.HasSuffix(pth, "/") {
		pth = pth[:len(pth)-1]
	}
	if pth == a.state.Path {
		return nil
	}
	entry, parents := a.findLoadedEntry(pth)
	if entry == nil {
		var err error
		entry, err = a.GetEntry(pth)
		if err != nil {
			return err
		}
	}
	if len(a.history) > a.historyIdx+1 {
		a.history = a.history[:a.historyIdx+1]
	}
	a.history = append(a.history, pth)
	a.historyIdx = len(a.history) - 1
	a.state.Path = a.history[a.historyIdx]
	a.cacheLock.Lock()
	a.cachedEnvs = make(map[string][]string)
	a.cacheLock.Unlock()
	err := a.loadEntry(entry, parents)
	if err != nil {
		return err
	}
	return nil
}

// GoBack은 히스토리의 이전 경로로 돌아간다.
func (a *App) GoBack() error {
	if a.historyIdx < 0 {
		// 아쉽게도 고치지 못한 경쟁 상태가 있다
		a.historyIdx = 0
	}
	if a.historyIdx <= 0 {
		return fmt.Errorf("no previous entry")
	}
	pth := a.history[a.historyIdx-1]
	entry, parents := a.findLoadedEntry(pth)
	if entry == nil {
		var err error
		entry, err = a.GetEntry(pth)
		if err != nil {
			return err
		}
	}
	a.historyIdx--
	a.state.Path = pth
	err := a.loadEntry(entry, parents)
	if err != nil {
		return err
	}
	return nil
}

// GoForward는 히스토리의 앞쪽 경로로 다시 간다.
func (a *App) GoForward() error {
	if a.historyIdx > len(a.history)-1 {
		// 아쉽게도 고치지 못한 경쟁 상태가 있다
		a.historyIdx = len(a.history) - 1
	}
	if a.historyIdx >= len(a.history)-1 {
		return fmt.Errorf("no next entry")
	}
	pth := a.history[a.historyIdx+1]
	entry, parents := a.findLoadedEntry(pth)
	if entry == nil {
		var err error
		entry, err = a.GetEntry(pth)
		if err != nil {
			return err
		}
	}
	a.historyIdx++
	a.state.Path = pth
	err := a.loadEntry(entry, parents)
	if err != nil {
		return err
	}
	return nil
}

// SetAssignedOnly는 assignedOnly 옵션을 켜거나 끈다.
// 켜면 루트가 하위 항목 대신 사용자의 태스크를 보여준다.
func (a *App) SetAssignedOnly(only bool) error {
	a.state.Options.AssignedOnly = only
	value, err := json.Marshal(only)
	if err != nil {
		return err
	}
	err = setUserData(a.host, a.session, a.user, "options.assigned_only", string(value))
	if err != nil {
		return err
	}
	return nil
}

// ListAllEntries는 항목의 모든 하위 항목을 보여준다.
func (a *App) ListAllEntries(path string) ([]*forge.Entry, error) {
	ents, err := subEntries(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	sort.Slice(ents, func(i, j int) bool {
		cmp := strings.Compare(ents[i].Type, ents[j].Type)
		if cmp != 0 {
			return cmp < 0
		}
		sorter := a.entrySorters[ents[i].Type]
		dir := 1
		if sorter.Descending {
			dir = -1
		}
		cmp = func() int {
			prop := sorter.Property
			if prop == "" {
				return 0
			}
			ip := ents[i].Property[prop]
			jp := ents[j].Property[prop]
			if ip == nil {
				return -1
			}
			if jp == nil {
				return 1
			}
			cmp = strings.Compare(ip.Type, jp.Type)
			if cmp != 0 {
				return cmp
			}
			if ip.Value == "" {
				cmp++
			}
			if jp.Value == "" {
				cmp--
			}
			if cmp != 0 {
				// 없는 값이 있는 값보다 우선하면 안 된다.
				dir = 1
				return cmp
			}
			if ip.Type == "int" {
				iv, _ := strconv.Atoi(ip.Value)
				jv, _ := strconv.Atoi(jp.Value)
				if iv < jv {
					return -1
				}
				if iv > jv {
					return 1
				}
				return 0
			}
			return strings.Compare(ip.Value, jp.Value)
		}()
		if cmp != 0 {
			return dir*cmp < 0
		}
		cmp = strings.Compare(ents[i].Name(), ents[j].Name())
		if cmp != 0 {
			return dir*cmp < 0
		}
		return true
	})
	return ents, nil
}

type Sorter struct {
	Property   string
	Descending bool
}

func (a *App) makeEntrySorters(entryPageSortProperty map[string]string) map[string]Sorter {
	sorters := make(map[string]Sorter)
	for typ, prop := range entryPageSortProperty {
		if prop == "" {
			continue
		}
		desc := false
		prefix := string(prop[0])
		if prefix == "+" {
		} else if prefix == "-" {
			desc = true
		} else {
			continue
		}
		prop = prop[1:]
		sorters[typ] = Sorter{Property: prop, Descending: desc}
	}
	return sorters
}

// ParentEntries는 항목의 부모 항목들을 가져온다.
func (a *App) ParentEntries(path string) ([]*forge.Entry, error) {
	parents, err := parentEntries(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	return parents, nil
}

// SessionInfo는 로그인한 사용자의 세션 정보다.
type SessionInfo struct {
	User    string
	Session string
}

// Login은 forge 로그인 페이지를 열고, 로그인되면 사용자 이름을 반환한다.
func (a *App) Login() (string, error) {
	a.loginLock.Lock()
	if a.loginCancel != nil {
		a.loginCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.loginCancel = cancel
	a.loginLock.Unlock()
	defer cancel()
	info, err := loopbackLogin(ctx, a.host)
	if err != nil {
		return "", fmt.Errorf("login: %v", err)
	}
	a.user = info.User
	a.session = info.Session
	err = a.writeSession()
	if err != nil {
		return "", fmt.Errorf("write session: %v", err)
	}
	err = a.afterLogin()
	if err != nil {
		return "", err
	}
	fmt.Println("login done")
	return a.user, nil
}

func (a *App) afterLogin() error {
	user, err := getSessionUser(a.host, a.session)
	if err != nil {
		return fmt.Errorf("get session user: %v", err)
	}
	a.user = user.Name
	err = ensureUserDataSection(a.host, a.session, a.user)
	if err != nil {
		return fmt.Errorf("ensure user data section: %v", err)
	}
	a.state = a.newState()
	a.state.User = user
	err = a.ReloadBase(true)
	if err != nil {
		return fmt.Errorf("reload base: %v", err)
	}
	path := "/"
	if len(a.state.RecentPaths) != 0 {
		path = a.state.RecentPaths[0]
	}
	err = a.GoTo(path) // 히스토리에 페이지가 적어도 하나는 있어야 한다
	if err != nil {
		// 항목이 지워졌거나 복구할 수 없는 상태일 수 있다.
		// 대신 루트에서 시작한다.
		err = a.GoTo("/")
		if err != nil {
			return err
		}
		return nil
	}
	return nil
}

func (a *App) ReloadEntry() error {
	pth := "/"
	if len(a.history) != 0 {
		pth = a.history[a.historyIdx]
	}
	if a.state.Options.AssignedOnly {
		a.tasks = nil
	}
	entry, err := a.GetEntry(pth)
	if err != nil {
		return err
	}
	return a.loadEntry(entry, nil)
}

// loadEntry는 항목의 부모와 자식들을 상태에 불러온다.
// parents가 nil이면 부모 항목들을 자식들과 병렬로 가져온다.
func (a *App) loadEntry(entry *forge.Entry, parents []*forge.Entry) error {
	if entry == nil {
		return fmt.Errorf("nil entry")
	}
	err := a.ReloadBase(false)
	if err != nil {
		return err
	}
	path := a.state.Path
	atLeaf := entry.Type == a.config.LeafEntryType
	showTasks := a.state.Options.AssignedOnly && !atLeaf
	a.state.Entry = entry
	a.state.AtLeaf = atLeaf
	var parentErr error
	var childErr error
	var entries []*forge.Entry
	var elements []*Elem
	var wg sync.WaitGroup
	if parents == nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parents, parentErr = a.ParentEntries(path)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if atLeaf {
			elements, childErr = a.ListElements(path)
			return
		}
		if showTasks {
			entries, childErr = a.taskEntriesAt(path)
			return
		}
		entries, childErr = a.ListAllEntries(path)
	}()
	wg.Wait()
	if parentErr != nil {
		return parentErr
	}
	if childErr != nil {
		return childErr
	}
	a.state.ParentEntries = parents
	if entries == nil {
		entries = []*forge.Entry{}
	}
	if elements == nil {
		elements = []*Elem{}
	}
	a.loadedEntries = entries
	if showTasks && pathDepth(path) >= taskGroupDepths[a.state.Options.TaskGroupBy] {
		// loadedEntries 조회는 현재 항목의 바로 아래 자식을 기대한다.
		a.loadedEntries = nil
	}
	slimEntries := make([]*forge.Entry, len(entries))
	for i, e := range entries {
		slimEntries[i] = &forge.Entry{
			ID:           e.ID,
			Path:         e.Path,
			Type:         e.Type,
			Archived:     e.Archived,
			CreatedAt:    e.CreatedAt,
			UpdatedAt:    e.UpdatedAt,
			HasThumbnail: e.HasThumbnail,
			Property:     make(map[string]*forge.Property),
		}
		// 항목 목록은 상태를 그리며, 이것들만 필요하다.
		for _, name := range []string{"status", "temp_status"} {
			prop := e.Property[name]
			if prop != nil {
				slimEntries[i].Property[name] = prop
			}
		}
	}
	a.state.Entries = slimEntries
	a.state.Elements = elements
	return nil
}

// loopbackLogin은 루프백 포트와 임의의 state로 forge 로그인 페이지를 열고,
// forge가 그 포트로 세션을 보낼 때까지 기다린다.
// 5분이 지나거나 ctx가 취소되면 포기한다.
func loopbackLogin(ctx context.Context, host string) (SessionInfo, error) {
	state, err := GenerateRandomString(64)
	if err != nil {
		return SessionInfo{}, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return SessionInfo{}, err
	}
	got := make(chan SessionInfo, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/login" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.FormValue("state") != state {
			http.Error(w, "state mismatch", http.StatusBadRequest)
			return
		}
		info := SessionInfo{User: r.FormValue("user"), Session: r.FormValue("session")}
		select {
		case got <- info:
		default:
		}
		http.Redirect(w, r, "https://"+host+"/app-login-completed", http.StatusSeeOther)
	})}
	go srv.Serve(ln)
	defer func() {
		// 닫기 전에 리다이렉트가 브라우저에 닿게 한다.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	err = openPath("https://" + host + "/login?app_port=" + strconv.Itoa(port) + "&app_state=" + state)
	if err != nil {
		return SessionInfo{}, fmt.Errorf("open login page: %v", err)
	}
	select {
	case info := <-got:
		return info, nil
	case <-ctx.Done():
		return SessionInfo{}, ctx.Err()
	case <-time.After(5 * time.Minute):
		return SessionInfo{}, fmt.Errorf("timed out")
	}
}

// readSession은 설정 파일에서 세션을 읽는다.
func (a *App) readSession() error {
	data, err := readConfigFile("forge/session")
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	a.session = strings.TrimSpace(string(data))
	return nil
}

// writeSession은 설정 파일에 세션을 쓴다.
func (a *App) writeSession() error {
	data := []byte(a.session)
	err := writeConfigFile("forge/session", data)
	if err != nil {
		return err
	}
	return nil
}

// removeSession은 세션 설정 파일을 지운다.
func (a *App) removeSession() error {
	a.user = ""
	a.session = ""
	err := removeConfigFile("forge/session")
	if err != nil {
		return err
	}
	return nil
}

// Options는 설정 파일로 기억할 앱의 옵션이다.
// 사용자와 밀접한 옵션은 대신 호스트가 기억한다.
type Options struct {
	AssignedOnly bool
	// TaskStatusFilter는 TaskStatuses로 태스크를 거르는 기능을 켠다.
	TaskStatusFilter bool
	// TaskStatuses는 태스크를 이 상태들로 제한한다. 비어 있으면 전부다.
	TaskStatuses []string
	// TaskGroupBy는 태스크를 경로의 단계("", "show", "category", "group")로 묶는다.
	TaskGroupBy string
}

func (a *App) ReloadUserData() error {
	sec, err := getUserDataSection(a.host, a.session, a.user, "canal")
	if err != nil {
		return err
	}
	err = json.Unmarshal([]byte(sec.Data["options.assigned_only"]), &a.state.Options.AssignedOnly)
	if err != nil {
		// 비었거나 잘못된 데이터다. 기본값으로 정한다.
		a.state.Options.AssignedOnly = false
	}
	err = json.Unmarshal([]byte(sec.Data["options.task_status_filter"]), &a.state.Options.TaskStatusFilter)
	if err != nil {
		// 비었거나 잘못된 데이터다. 기본값으로 정한다.
		a.state.Options.TaskStatusFilter = false
	}
	a.state.Options.TaskStatuses = make([]string, 0)
	if sec.Data["options.task_statuses"] != "" {
		var stats []string
		err = json.Unmarshal([]byte(sec.Data["options.task_statuses"]), &stats)
		if err == nil && stats != nil {
			a.state.Options.TaskStatuses = stats
		}
	}
	a.state.Options.TaskGroupBy = ""
	if sec.Data["options.task_group_by"] != "" {
		var groupBy string
		err = json.Unmarshal([]byte(sec.Data["options.task_group_by"]), &groupBy)
		if err == nil && taskGroupDepths[groupBy] != 0 {
			a.state.Options.TaskGroupBy = groupBy
		}
	}
	a.state.ExposedProperties = make(map[string][]string)
	for key, data := range sec.Data {
		_, entType, found := strings.Cut(key, "exposed_properties.")
		if !found {
			continue
		}
		var props []string
		err = json.Unmarshal([]byte(data), &props)
		if err != nil {
			// 잘못된 데이터다. 기본값으로 정한다.
			props = make([]string, 0)
		}
		a.state.ExposedProperties[entType] = props
	}
	return nil
}

func (a *App) ToggleExposeProperty(entType, prop string) error {
	props := a.state.ExposedProperties[entType]
	if props == nil {
		props = make([]string, 0)
	}
	idx := -1
	for i, p := range props {
		if p == prop {
			idx = i
			break
		}
	}
	if idx == -1 {
		props = append(props, prop)
	} else {
		props = append(props[:idx], props[idx+1:]...)
	}
	data, err := json.Marshal(props)
	if err != nil {
		return err
	}
	err = setUserData(a.host, a.session, a.user, "exposed_properties."+entType, string(data))
	if err != nil {
		return err
	}
	a.state.ExposedProperties[entType] = props
	return nil
}

// addRecentPath는 경로를 최근 경로의 맨 앞에 넣는다.
// 이미 최근 경로에 있으면 맨 앞으로 옮긴다.
func (a *App) addRecentPath(path string) error {
	err := arrangeRecentPaths(a.host, a.session, path, 0)
	if err != nil {
		return err
	}
	paths := make([]string, 0)
	for _, pth := range a.state.RecentPaths {
		if path != pth {
			paths = append(paths, pth)
		}
	}
	a.state.RecentPaths = append([]string{path}, paths...)
	return nil
}

// Logout은 마지막으로 로그인한 사용자의 세션 정보를 잊는다.
func (a *App) Logout() error {
	a.tasks = nil
	a.state = a.newState()
	err := a.removeSession()
	if err != nil {
		return err
	}
	return nil
}

// GenerateRandomString은 영문자와 숫자로 된 길이 'n'의 임의 문자열을 반환한다.
func GenerateRandomString(n int) (string, error) {
	const letters = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	ret := make([]byte, n)
	for i := 0; i < n; i++ {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if err != nil {
			return "", err
		}
		ret[i] = letters[num.Int64()]
	}
	return string(ret), nil
}

// Program은 프로그램 정보다.
type Program struct {
	Name      string
	NotFound  bool
	Ext       string
	CreateCmd []string
	OpenCmd   []string
}

// Program은 주어진 이름의 Program을 반환한다.
// 프로그램을 찾지 못했거나 정보가 덜 채워졌으면 에러를 반환한다.
func (a *App) Program(prog string) *Program {
	return a.program[prog]
}

func (a *App) legacyPrograms(programs []string) []string {
	legacy := make([]string, 0)
	for _, prog := range programs {
		if a.program[prog] == nil {
			legacy = append(legacy, prog)
		}
	}
	return legacy
}

// ReloadUserSetting은 호스트에서 사용자 설정을 가져와 기억한다.
func (a *App) ReloadUserSetting() error {
	setting, err := getUserSetting(a.host, a.session, a.user)
	if err != nil {
		return err
	}
	if setting.ProgramsInUse == nil {
		// 설정이 하나도 없는 사용자에게는 호스트가 이것들을 nil로 둔다.
		setting.ProgramsInUse = make([]string, 0)
	}
	if setting.RecentPaths == nil {
		setting.RecentPaths = make([]string, 0)
	}
	a.state.LegacyPrograms = a.legacyPrograms(setting.ProgramsInUse)
	a.state.ProgramsInUse = setting.ProgramsInUse
	a.state.RecentPaths = setting.RecentPaths
	a.entrySorters = a.makeEntrySorters(setting.EntryPageSortProperty)
	return nil
}

// AddProgramInUse는 사용 중인 프로그램을 사용자가 원하는 자리에 넣는다.
func (a *App) AddProgramInUse(prog string, at int) error {
	err := arrangeProgramInUse(a.host, a.session, prog, at)
	if err != nil {
		return err
	}
	key := func(s string) string { return s }
	a.state.ProgramsInUse = forge.Arrange(a.state.ProgramsInUse, prog, at, key, false)
	return nil
}

// RemoveProgramInUse는 사용 중인 프로그램을 뺀다.
func (a *App) RemoveProgramInUse(prog string) error {
	err := arrangeProgramInUse(a.host, a.session, prog, -1)
	if err != nil {
		return err
	}
	key := func(s string) string { return s }
	a.state.ProgramsInUse = forge.Arrange(a.state.ProgramsInUse, prog, -1, key, false)
	return nil
}

// getEnv는 `env`에서 환경 변수의 값을 가져온다.
// 변수를 찾지 못하면 빈 문자열을 반환한다.
func getEnv(key string, env []string) string {
	for i := len(env) - 1; i >= 0; i-- {
		e := env[i]
		kv := strings.SplitN(e, "=", -1)
		if len(kv) != 2 {
			continue
		}
		k := strings.TrimSpace(kv[0])
		v := strings.TrimSpace(kv[1])
		if k == key {
			return v
		}
	}
	return ""
}

// setEnv는 `env`에 환경 변수의 값을 정한다.
func setEnv(key, val string, env []string) []string {
	idx := -1
	for i := len(env) - 1; i >= 0; i-- {
		e := env[i]
		kv := strings.SplitN(e, "=", -1)
		if len(kv) != 2 {
			continue
		}
		k := strings.TrimSpace(kv[0])
		if k == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		env = append(env, key+"="+val)
		return env
	}
	env[idx] = key + "=" + val
	return env
}

// evalEnvString은 문자열의 환경 변수를 채운다.
func evalEnvString(v string, env []string) string {
	reA := regexp.MustCompile(`[$]\w+`)
	reB := regexp.MustCompile(`[$][{]\w+[}]`)
	for {
		a := reA.FindStringIndex(v)
		b := reB.FindStringIndex(v)
		if a == nil && b == nil {
			break
		}
		var idxs []int
		if a != nil && b != nil {
			if a[0] < b[0] {
				idxs = a
			} else {
				idxs = b
			}
		} else {
			if a != nil {
				idxs = a
			}
			if b != nil {
				idxs = b
			}
		}
		s := idxs[0]
		e := idxs[1]
		pre := v[:s]
		post := v[e:]
		envk := v[s+1 : e]
		envk = strings.TrimPrefix(envk, "{")
		envk = strings.TrimSuffix(envk, "}")
		envv := getEnv(envk, env)
		v = pre + envv + post
	}
	return v
}

// EntryEnvirons는 항목의 environ들을 가져온다.
func (a *App) EntryEnvirons(path string) ([]string, error) {
	// 경로마다 한 번만 묻도록 캐시된 environ을 먼저 확인한다.
	// 캐시는 사용자가 다시 불러오거나 다른 항목으로 옮길 때까지 남는다.
	env := os.Environ()
	forgeEnv, err := entryEnvirons(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	for _, e := range forgeEnv {
		env = setEnv(e.Name, e.Eval, env)
	}
	for _, e := range a.config.Envs {
		kv := strings.SplitN(e, "=", 2)
		env = setEnv(kv[0], kv[1], env)
	}
	sec, err := getUserDataSection(a.host, a.session, a.user, "environ")
	if err != nil {
		// TODO: 에러 메시지에 기대면 안 된다.
		if err.Error() != "user data section is not exists: environ" {
			return nil, err
		}
	}
	if sec != nil {
		for key, val := range sec.Data {
			env = setEnv(key, val, env)
		}
	}
	return env, nil
}

// NewElement는 씬 파일을 만들어 새 요소를 만든다.
func (a *App) NewElement(path, name, prog string) error {
	env, err := a.EntryEnvirons(path)
	if err != nil {
		return err
	}
	sceneDir := getEnv("SCENE_DIR", env)
	if sceneDir == "" {
		return fmt.Errorf("no scene directory information: check SCENE_DIR environ")
	}
	sceneDir = evalEnvString(sceneDir, env)
	err = os.MkdirAll(sceneDir, 0755)
	if err != nil {
		return err
	}
	sceneNameEnv := "SCENE_NAME"
	if name == "" {
		sceneNameEnv = "MAIN_SCENE_NAME"
	}
	sceneName := getEnv(sceneNameEnv, env)
	if sceneName == "" {
		return fmt.Errorf("no scene name information: check " + sceneNameEnv + " environ")
	}
	pg := a.Program(prog)
	if pg == nil {
		return fmt.Errorf("unknown program: %s", prog)
	}
	env = append(env, "ELEM="+name)
	env = append(env, "EXT="+pg.Ext)
	env = append(env, "FORGE_SESSION="+a.session)
	// 요소의 가장 최신 버전을 찾아 1을 더한다.
	var scene string
	verPre := "v"
	verDigits := "001"
	// NEW_VER environ이 정의되어 있으면 verPre, verDigits를 덮어쓴다.
	ver := getEnv("NEW_VER", env)
	if ver != "" {
		for i := len(ver) - 1; i >= 0; i-- {
			_, err := strconv.Atoi(string(ver[i]))
			if err != nil {
				verPre = ver[:i+1]
				verDigits = ver[i+1:]
			}
		}
	}
	nDigits := len(verDigits)
	start, _ := strconv.Atoi(verDigits)
	last, err := a.LastVersionOfElement(path, name, prog)
	if err != nil {
		e := &ElemNotExistError{}
		if !errors.As(err, &e) {
			return err
		}
	}
	if last != "" {
		last = strings.TrimPrefix(last, "v")
		n, err := strconv.Atoi(last)
		if err != nil {
			return err
		}
		start = n + 1
	}
	for n := start; ; n++ {
		v := strconv.Itoa(n)
		z := nDigits - len(v)
		if z < 0 {
			z = 0
		}
		ver := verPre + strings.Repeat("0", z) + v
		env = setEnv("VER", ver, env)
		name := evalEnvString(sceneName, env)
		scene = sceneDir + "/" + name
		_, err := os.Stat(scene)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			// 존재하지 않는 첫 씬 경로를 찾았다.
			break
		}
	}
	if scene == "" {
		return fmt.Errorf("couldn't get appropriate scene name:", sceneName)
	}
	env = append(env, "SCENE="+scene)
	createCmd := make([]string, 0, len(pg.CreateCmd))
	for _, c := range pg.CreateCmd {
		c = evalEnvString(c, env)
		c = strings.TrimSpace(c)
		if c != "" {
			createCmd = append(createCmd, c)
		}
	}
	cmd := exec.Command(createCmd[0], createCmd[1:]...)
	cmd.Dir = sceneDir
	cmd.Env = env
	b, err := cmd.CombinedOutput()
	out := string(b)
	fmt.Println(out)
	if err != nil {
		fmt.Println(err)
	}
	err = a.addRecentPath(path)
	if err != nil {
		return err
	}
	return nil
}

// Elem은 파트의 요소다.
// 앱에서 Elem은 파트 디렉토리 안에서 이름 규칙으로 묶을 수 있는 파일 묶음을 나타낸다.
type Elem struct {
	Name     string
	Program  string
	Versions []Version
}

// Version은 요소의 버전이다.
// 앱에서 Version은 파트 디렉토리 안에서 요소 묶음에 속한 파일 하나를 나타낸다.
type Version struct {
	Name  string
	Num   int
	Scene string
}

// ListElements는 파트 항목의 요소들을 버전과 함께 반환한다.
func (a *App) ListElements(path string) ([]*Elem, error) {
	env, err := a.EntryEnvirons(path)
	if err != nil {
		return nil, err
	}
	sceneDir := getEnv("SCENE_DIR", env)
	if sceneDir == "" {
		return nil, fmt.Errorf("no scene directory information: check SCENE_DIR environ")
	}
	sceneDir = evalEnvString(sceneDir, env)
	sceneName := getEnv("SCENE_NAME_QUERY", env)
	sceneName = evalEnvString(sceneName, env)
	reName, err := regexp.Compile("^" + sceneName + "$") // 전체가 맞아야 한다
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(sceneDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return []*Elem{}, nil
	}
	programOf := make(map[string]*Program)
	for _, p := range a.config.Programs {
		programOf[p.Ext] = p
	}
	elem := make(map[string]*Elem, 0)
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		idxs := reName.FindStringSubmatchIndex(name)
		el := string(reName.ExpandString([]byte{}, "$ELEM", name, idxs))
		ver := string(reName.ExpandString([]byte{}, "$VER", name, idxs))
		ext := string(reName.ExpandString([]byte{}, "$EXT", name, idxs))
		extra := string(reName.ExpandString([]byte{}, "$EXTRA", name, idxs))
		if extra != "" {
			continue
		}
		p := programOf[ext]
		if p == nil {
			continue
		}
		e := elem[el+"/"+p.Name]
		if e == nil {
			e = &Elem{
				Name:    el,
				Program: p.Name,
			}
		}
		v := Version{Name: ver, Scene: sceneDir + "/" + name}
		if strings.HasPrefix(ver, "v") {
			ver = ver[1:]
		}
		num, err := strconv.Atoi(ver)
		if err != nil {
			num = -1
		}
		v.Num = num
		e.Versions = append(e.Versions, v)
		elem[el+"/"+p.Name] = e
	}
	elems := make([]*Elem, 0, len(elem))
	for _, el := range elem {
		sort.Slice(el.Versions, func(i, j int) bool {
			cmp := el.Versions[i].Num - el.Versions[j].Num
			if cmp != 0 {
				return cmp > 0
			}
			// 자릿수가 더 많은 버전을 우선한다
			return len(el.Versions[i].Name) > len(el.Versions[j].Name)
		})
		elems = append(elems, el)
	}
	sort.Slice(elems, func(i, j int) bool {
		cmp := strings.Compare(elems[i].Name, elems[j].Name)
		if cmp != 0 {
			return cmp < 0
		}
		cmp = strings.Compare(elems[i].Program, elems[j].Program)
		return cmp <= 0
	})
	return elems, nil
}

func (a *App) LastVersionOfElement(path, elem, prog string) (string, error) {
	pg := a.Program(prog)
	if pg == nil {
		return "", fmt.Errorf("unknown program: %s", prog)
	}
	env, err := a.EntryEnvirons(path)
	if err != nil {
		return "", err
	}
	sceneDir := getEnv("SCENE_DIR", env)
	if sceneDir == "" {
		return "", fmt.Errorf("no scene directory information: check SCENE_DIR environ")
	}
	sceneDir = evalEnvString(sceneDir, env)
	sceneNameEnv := "SCENE_NAME"
	if elem == "" {
		sceneNameEnv = "MAIN_SCENE_NAME"
	}
	sceneName := getEnv(sceneNameEnv, env)
	if sceneName == "" {
		return "", fmt.Errorf("no scene name information: check " + sceneNameEnv + " environ")
	}
	env = append(env, "ELEM="+elem)
	env = append(env, `VER=(?P<VER>[vV]\d+)`)
	env = append(env, "EXT="+pg.Ext)
	sceneName = evalEnvString(sceneName, env)
	scene := sceneDir + "/" + sceneName
	scene = evalEnvString(scene, env)
	reName, err := regexp.Compile("^" + sceneName + "$") // 전체가 맞아야 한다
	if err != nil {
		return "", err
	}
	files, err := os.ReadDir(sceneDir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return "", fmt.Errorf("not found scene directory: %v", sceneDir)
	}
	vers := make([]Version, 0)
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		idxs := reName.FindStringSubmatchIndex(name)
		if idxs == nil {
			continue
		}
		ver := string(reName.ExpandString([]byte{}, "$VER", name, idxs))
		v := Version{Name: ver}
		if strings.HasPrefix(ver, "v") {
			ver = ver[1:]
		}
		num, err := strconv.Atoi(ver)
		if err != nil {
			num = -1
		}
		v.Num = num
		vers = append(vers, v)
	}
	if len(vers) == 0 {
		return "", &ElemNotExistError{elem: elem}
	}
	sort.Slice(vers, func(i, j int) bool {
		cmp := vers[i].Num - vers[j].Num
		if cmp != 0 {
			return cmp > 0
		}
		// 자릿수가 더 많은 버전을 우선한다
		return len(vers[i].Name) > len(vers[j].Name)
	})
	return vers[0].Name, nil
}

// SceneFile은 주어진 인수 조합에 맞는 씬 파일 경로를 반환한다.
func (a *App) SceneFile(path, elem, ver, prog string) (string, error) {
	if ver == "" {
		last, err := a.LastVersionOfElement(path, elem, prog)
		if err != nil {
			return "", err
		}
		ver = last
	}
	pg := a.Program(prog)
	if pg == nil {
		return "", fmt.Errorf("unknown program: %s", prog)
	}
	env, err := a.EntryEnvirons(path)
	if err != nil {
		return "", err
	}
	sceneDir := getEnv("SCENE_DIR", env)
	if sceneDir == "" {
		return "", fmt.Errorf("no scene directory information: check SCENE_DIR environ")
	}
	sceneDir = evalEnvString(sceneDir, env)
	sceneNameEnv := "SCENE_NAME"
	if elem == "" {
		sceneNameEnv = "MAIN_SCENE_NAME"
	}
	sceneName := getEnv(sceneNameEnv, env)
	if sceneName == "" {
		return "", fmt.Errorf("no scene name information: check " + sceneNameEnv + " environ")
	}
	env = append(env, "ELEM="+elem)
	env = append(env, "VER="+ver)
	env = append(env, "EXT="+pg.Ext)
	sceneName = evalEnvString(sceneName, env)
	scene := sceneDir + "/" + sceneName
	scene = evalEnvString(scene, env)
	return scene, nil
}

// OpenScene은 인수(path, elem, ver, prog)에 맞는 씬을 연다.
func (a *App) OpenScene(path, elem, ver, prog string) error {
	if ver == "" {
		last, err := a.LastVersionOfElement(path, elem, prog)
		if err != nil {
			return err
		}
		ver = last
	}
	pg := a.Program(prog)
	if pg == nil {
		return fmt.Errorf("unknown program: %s", prog)
	}
	env, err := a.EntryEnvirons(path)
	if err != nil {
		return err
	}
	sceneDir := getEnv("SCENE_DIR", env)
	if sceneDir == "" {
		return fmt.Errorf("no scene directory information: check SCENE_DIR environ")
	}
	sceneDir = evalEnvString(sceneDir, env)
	sceneNameEnv := "SCENE_NAME"
	if elem == "" {
		sceneNameEnv = "MAIN_SCENE_NAME"
	}
	sceneName := getEnv(sceneNameEnv, env)
	if sceneName == "" {
		return fmt.Errorf("no scene name information: check " + sceneNameEnv + " environ")
	}
	env = append(env, "ELEM="+elem)
	env = append(env, "VER="+ver)
	env = append(env, "EXT="+pg.Ext)
	env = append(env, "FORGE_SESSION="+a.session)
	sceneName = evalEnvString(sceneName, env)
	scene := sceneDir + "/" + sceneName
	scene = evalEnvString(scene, env)
	env = append(env, "SCENE="+scene)
	openCmd := make([]string, 0, len(pg.OpenCmd))
	for _, c := range pg.OpenCmd {
		c = evalEnvString(c, env)
		c = strings.TrimSpace(c)
		if c != "" {
			openCmd = append(openCmd, c)
		}
	}
	cmd := exec.Command(openCmd[0], openCmd[1:]...)
	cmd.Dir = filepath.Dir(scene)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Start()
	if err != nil {
		fmt.Println(err)
	}
	if err == nil {
		// 자식이 끝나면 거둔다.
		// 그러지 않으면 canal이 끝날 때까지 좀비로 남는다.
		go cmd.Wait()
	}
	err = a.addRecentPath(path)
	if err != nil {
		return err
	}
	return nil
}

// Dir은 항목의 디렉토리 경로를 반환한다.
func (a *App) Dir(path string) (string, error) {
	ent, err := getEntry(a.host, a.session, path)
	if err != nil {
		return "", err
	}
	dirTmpl, ok := a.config.Dir[ent.Type]
	if !ok {
		return "", fmt.Errorf("directory not specified")
	}
	env, err := a.EntryEnvirons(path)
	if err != nil {
		return "", err
	}
	dir := evalEnvString(dirTmpl, env)
	return dir, nil
}

// DirExists는 디렉토리 경로가 파일 시스템에 있는지를 반환한다.
func (a *App) DirExists(dir string) (bool, error) {
	_, err := os.Stat(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		return false, nil
	}
	return true, nil
}

// openPath는 파일, 디렉토리, url일 수 있는 경로를 연다.
// 시스템 기본 핸들러로 열고, 그것이 끝나기를 기다리지 않는다.
func openPath(path string) error {
	var open []string
	switch runtime.GOOS {
	case "windows":
		open = []string{"cmd", "/c", "start " + path}
	case "darwin":
		open = []string{"open", path}
	case "linux":
		open = []string{"xdg-open", path}
	default:
		log.Fatalf("unsupported os: %s", runtime.GOOS)
	}
	cmd := exec.Command(open[0], open[1:]...)
	err := cmd.Start()
	if err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Open은 디렉토리를 열거나 파일을 실행한다.
func (a *App) Open(path string) error {
	_, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return openPath(path)
}

// OpenDir은 현재 OS의 파일 브라우저로 디렉토리를 연다.
func (a *App) OpenDir(dir string) error {
	_, err := os.Stat(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		err = os.MkdirAll(dir, 0755)
		if err != nil {
			return err
		}
	}
	return openPath(dir)
}

// OpenURL은 항목의 정보를 보여주는 url 페이지를 연다.
func (a *App) OpenURL(path string) error {
	return openPath("https://" + a.host + path)
}

func (a *App) GetClipboardText() (string, error) {
	return wails.ClipboardGetText(a.ctx)
}

func (a *App) Quit() {
	wails.Quit(a.ctx)
}
