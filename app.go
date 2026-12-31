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

// App struct
type App struct {
	ctx     context.Context
	config  *Config
	host    string
	user    string
	session string
	program map[string]*Program
	state   *State
	// hold cacheLock before modify cachedEnvs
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

// NewApp creates a new App application struct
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

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// Prepare prepares start up of the app gui.
// It is similar to startup, but I need separate method for functions
// those return error.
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

// ReloadBase reloads base information needed by the app from the host.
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
			// may be the session is expired, remove the session then try again.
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
		// Tasks depend on the options in the user data.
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

// GetEntry gets entry info from host.
func (a *App) GetEntry(path string) (*forge.Entry, error) {
	ent, err := getEntry(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	return ent, nil
}

// findThumbPath returns the thumbnail owner path for path from loaded state.
// The second return value is false when path is not present in loaded state.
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

// GetThumbnail returns a data url of the thumbnail of an entry, or of its
// closest parent that has one.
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

// ReloadGlobals loads global settings for all base entry types in parallel.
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
	// Loaded indicates whether last ReloadBase was successful.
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
	// TaskElements holds names of assigned elements by path of their task.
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

// findLoadedEntry returns an entry and its parents from current state when available.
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

// GoTo goes to a path.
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

// GoBack goes back to the previous path in history.
func (a *App) GoBack() error {
	if a.historyIdx < 0 {
		// there is race condition I couldn't fix unfortunately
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

// GoForward goes again to the forward path in history.
func (a *App) GoForward() error {
	if a.historyIdx > len(a.history)-1 {
		// there is race condition I couldn't fix unfortunately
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

// SetAssignedOnly set assignedOnly option enabled/disabled.
// When enabled, the root shows tasks of the user instead of its sub entries.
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

// ListAllEntries shows all sub entries of an entry.
func (a *App) ListAllEntries(path string) ([]*forge.Entry, error) {
	ents, err := subEntries(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	sortEntries(ents, a.entrySorters)
	return ents, nil
}

// sortEntries sorts entries by their type, then by the sort property of that type.
// It is the order forge lists entries in.
// An entry without a value comes last in both directions,
// and entries with the same value come in the order of their names.
func sortEntries(ents []*forge.Entry, sorters map[string]Sorter) {
	sort.SliceStable(ents, func(i, j int) bool {
		cmp := strings.Compare(ents[i].Type, ents[j].Type)
		if cmp != 0 {
			return cmp < 0
		}
		sorter := sorters[ents[i].Type]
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
			if ip == nil {
				return -1
			}
			jp := ents[j].Property[prop]
			if jp == nil {
				return 1
			}
			// properties of the same name can still differ in type.
			cmp := dir * strings.Compare(ip.Type, jp.Type)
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
				return cmp
			}
			cmp = dir * forge.CompareProperty(ip.Type, ip.Value, jp.Value)
			if cmp != 0 {
				return cmp
			}
			return strings.Compare(ents[i].Name(), ents[j].Name())
		}()
		if cmp != 0 {
			return cmp < 0
		}
		cmp = dir * strings.Compare(ents[i].Path, ents[j].Path)
		return cmp < 0
	})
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

// ParentEntries get parent entries of an entry.
func (a *App) ParentEntries(path string) ([]*forge.Entry, error) {
	parents, err := parentEntries(a.host, a.session, path)
	if err != nil {
		return nil, err
	}
	return parents, nil
}

// SessionInfo is a session info of logged in user.
type SessionInfo struct {
	User    string
	Session string
}

// Login opens the forge login page and returns the user name once logged in.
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
	err = a.GoTo(path) // at least one page needed in history
	if err != nil {
		// the entry might be deleted, or in an unrecoverable state.
		// start from root instead.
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

// dueToShow returns the due of an entry for the entry list to draw.
// It is nil without a due, and for a finished entry, as forge hides the due of one.
func (a *App) dueToShow(e *forge.Entry) *forge.Property {
	due := e.Property["due"]
	if due == nil || due.Value == "" {
		return nil
	}
	status := ""
	prop := e.Property["status"]
	if prop != nil {
		status = prop.Value
	}
	end := a.Global(e.Type, "end_status")
	if end != nil && isEndStatus(end.Value, status) {
		return nil
	}
	return due
}

// loadEntry loads the parents and children of entry into state.
// When parents is nil, it fetches parent entries in parallel with children.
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
		// Lookups on loadedEntries expect direct children of the current entry.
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
		// the entry list draws the status, and needs only these.
		for _, name := range []string{"status", "temp_status"} {
			prop := e.Property[name]
			if prop != nil {
				slimEntries[i].Property[name] = prop
			}
		}
		// it also draws the due, when there is one to show.
		due := a.dueToShow(e)
		if due != nil {
			slimEntries[i].Property["due"] = due
		}
	}
	a.state.Entries = slimEntries
	a.state.Elements = elements
	return nil
}

// loopbackLogin opens the forge login page with a loopback port and a random
// state, and waits until forge posts the session to that port.
// It gives up after 5 minutes, or when ctx is canceled.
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
		// Let the redirect reach the browser before closing.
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

// readSession reads session from a config file.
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

// writeSession writes session to a config file.
func (a *App) writeSession() error {
	data := []byte(a.session)
	err := writeConfigFile("forge/session", data)
	if err != nil {
		return err
	}
	return nil
}

// removeSession removes sesson config file.
func (a *App) removeSession() error {
	a.user = ""
	a.session = ""
	err := removeConfigFile("forge/session")
	if err != nil {
		return err
	}
	return nil
}

// Options are options of the app those will remembered by config files.
// Note that options those are closely related with the user will remembered by host instead.
type Options struct {
	AssignedOnly bool
	// TaskStatusFilter enables filtering tasks by TaskStatuses.
	TaskStatusFilter bool
	// TaskStatuses limits tasks to these statuses, empty means all.
	TaskStatuses []string
	// TaskGroupBy groups tasks by path level ("", "show", "category", or "group").
	TaskGroupBy string
	// TaskSort is the sort property of tasks with its direction, like "+due" or "-due".
	// Tasks are sorted by path when it is empty or a direction alone.
	TaskSort string
}

func (a *App) ReloadUserData() error {
	sec, err := getUserDataSection(a.host, a.session, a.user, "canal")
	if err != nil {
		return err
	}
	err = json.Unmarshal([]byte(sec.Data["options.assigned_only"]), &a.state.Options.AssignedOnly)
	if err != nil {
		// Empty or invalid data. Set the default value.
		a.state.Options.AssignedOnly = false
	}
	err = json.Unmarshal([]byte(sec.Data["options.task_status_filter"]), &a.state.Options.TaskStatusFilter)
	if err != nil {
		// Empty or invalid data. Set the default value.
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
	err = json.Unmarshal([]byte(sec.Data["options.task_sort"]), &a.state.Options.TaskSort)
	if err != nil {
		// Empty or invalid data. Set the default value.
		a.state.Options.TaskSort = ""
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
			// Invalid data. Set the default value.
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

// addRecentPath adds a path to head of recent paths.
// If the path has already in recent paths, it will move to head instead.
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

// Logout forgets session info of latest logged in user.
func (a *App) Logout() error {
	a.tasks = nil
	a.state = a.newState()
	err := a.removeSession()
	if err != nil {
		return err
	}
	return nil
}

// GenerateRandomString returns random string that has length 'n', using alpha-numeric characters.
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

// Program is a program info.
type Program struct {
	Name      string
	NotFound  bool
	Ext       string
	CreateCmd []string
	OpenCmd   []string
}

// Program returns a Program of given name.
// It will return error when not found the program or it is incompleted.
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

// ReloadUserSetting get user setting from host, and remember it.
func (a *App) ReloadUserSetting() error {
	setting, err := getUserSetting(a.host, a.session, a.user)
	if err != nil {
		return err
	}
	if setting.ProgramsInUse == nil {
		// The host leaves these nil for a user without any setting.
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

// AddProgramInUse adds a in-use program to where user wants.
func (a *App) AddProgramInUse(prog string, at int) error {
	err := arrangeProgramInUse(a.host, a.session, prog, at)
	if err != nil {
		return err
	}
	key := func(s string) string { return s }
	a.state.ProgramsInUse = forge.Arrange(a.state.ProgramsInUse, prog, at, key, false)
	return nil
}

// RemoveProgramInUse removes a in-use program.
func (a *App) RemoveProgramInUse(prog string) error {
	err := arrangeProgramInUse(a.host, a.session, prog, -1)
	if err != nil {
		return err
	}
	key := func(s string) string { return s }
	a.state.ProgramsInUse = forge.Arrange(a.state.ProgramsInUse, prog, -1, key, false)
	return nil
}

// getEnv get value of an environment variable from `env`.
// It returns an empty string if it does not find the variable.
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

// setEnv set value of an environment variable to `env`.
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

// evalEnvString fills environment variables of a string.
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

// EntryEnvirons gets environs from an entry.
func (a *App) EntryEnvirons(path string) ([]string, error) {
	// check cached environs first to make only one query per path.
	// The cache is remained until user reloaded or moved to other entry.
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
		// TODO: shouldn't rely on error messages.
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

// NewElement creates a new element by creating a scene file.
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
	// find lastest version of the element, and increment 1 from it.
	var scene string
	verPre := "v"
	verDigits := "001"
	// override verPre, verDigits if NEW_VER environ defined.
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
			// found the first scene path that is not exists.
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
		// The last line of the output usually tells what went wrong.
		lines := strings.Split(strings.TrimSpace(out), "\n")
		msg := lines[len(lines)-1]
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("failed to create scene: %s", msg)
	}
	err = a.addRecentPath(path)
	if err != nil {
		return err
	}
	return nil
}

// Elem is an element of a part.
// Elem in the app represents a bunch of files in a part directory which can be grouped by a naming rule.
type Elem struct {
	Name     string
	Program  string
	Versions []Version
}

// Version is a version of an element.
// Version in the app represents a file in a part directory that is in an element group.
type Version struct {
	Name  string
	Num   int
	Scene string
}

// ListElements returns elements of a part entry each of which holds versions as well.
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
	reName, err := regexp.Compile("^" + sceneName + "$") // match as a whole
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
			// prefer version having more digits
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
	reName, err := regexp.Compile("^" + sceneName + "$") // match as a whole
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
		// prefer version having more digits
		return len(vers[i].Name) > len(vers[j].Name)
	})
	return vers[0].Name, nil
}

// SceneFile returns scene filepath for given arguments combination.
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

// OpenScene opens a scene that corresponds to the args (path, elem, ver, prog).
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
		return fmt.Errorf("failed to open scene: %w", err)
	}
	// Reap the child when it exits.
	// Otherwise it stays as a zombie until canal quits.
	go cmd.Wait()
	err = a.addRecentPath(path)
	if err != nil {
		return err
	}
	return nil
}

// Dir returns directory path of an entry.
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

// DirExists returns whether the directory path exists in filesystem.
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

// openPath opens a path which can be a file, directory, or url.
// openPath opens path with the system default handler without waiting for it to exit.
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

// Open opens a directory or run a file.
func (a *App) Open(path string) error {
	_, err := os.Stat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return openPath(path)
}

// OpenDir opens a directory using native file browser of current OS.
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

// OpenURL opens a url page which shows information about the entry.
func (a *App) OpenURL(path string) error {
	return openPath("https://" + a.host + path)
}

func (a *App) GetClipboardText() (string, error) {
	return wails.ClipboardGetText(a.ctx)
}

func (a *App) Quit() {
	wails.Quit(a.ctx)
}
