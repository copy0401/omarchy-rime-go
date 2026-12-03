// Package rime provides a cgo wrapper around librime for the omarchy-rime input method.
package rime

/*
#cgo pkg-config: rime
#include <rime_api.h>
#include <stdlib.h>
#include <string.h>

// Helper to get a string from a RimeChar* (null-terminated UTF-8)
static char* rime_strdup(const char* s) {
    if (!s) return NULL;
    return strdup(s);
}

static void rime_free_str(char* s) {
    if (s) free(s);
}

// RIME_STRUCT_INIT wrapper functions for structs that have data_size member
static void rime_struct_init_context(RimeContext* ctx) {
    RIME_STRUCT_INIT(RimeContext, *ctx);
}

static void rime_struct_init_status(RimeStatus* status) {
    RIME_STRUCT_INIT(RimeStatus, *status);
}

static void rime_struct_init_traits(RimeTraits* traits) {
    RIME_STRUCT_INIT(RimeTraits, *traits);
}

static void rime_struct_init_commit(RimeCommit* commit) {
    RIME_STRUCT_INIT(RimeCommit, *commit);
}

// Note: RimeSchemaList does NOT have data_size member, so no RIME_STRUCT_INIT needed
// Note: process_key takes (session_id, keycode, mask) - no RimeKeyEvent struct

// Wrapper functions to call API function pointers
static void api_initialize(RimeApi* api, RimeTraits* traits) {
    if (api && api->initialize) api->initialize(traits);
}

static void api_setup(RimeApi* api, RimeTraits* traits) {
    if (api && api->setup) api->setup(traits);
}

static RimeSessionId api_create_session(RimeApi* api) {
    if (api && api->create_session) return api->create_session();
    return 0;
}

static Bool api_process_key(RimeApi* api, RimeSessionId session_id, int keycode, int mask) {
    if (api && api->process_key) return api->process_key(session_id, keycode, mask);
    return False;
}

static Bool api_commit_composition(RimeApi* api, RimeSessionId session_id) {
    if (api && api->commit_composition) return api->commit_composition(session_id);
    return False;
}

static void api_clear_composition(RimeApi* api, RimeSessionId session_id) {
    if (api && api->clear_composition) api->clear_composition(session_id);
}

static Bool api_get_context(RimeApi* api, RimeSessionId session_id, RimeContext* context) {
    if (api && api->get_context) return api->get_context(session_id, context);
    return False;
}

static void api_free_context(RimeApi* api, RimeContext* context) {
    if (api && api->free_context) api->free_context(context);
}

static Bool api_get_status(RimeApi* api, RimeSessionId session_id, RimeStatus* status) {
    if (api && api->get_status) return api->get_status(session_id, status);
    return False;
}

static void api_free_status(RimeApi* api, RimeStatus* status) {
    if (api && api->free_status) api->free_status(status);
}

static Bool api_find_session(RimeApi* api, RimeSessionId session_id) {
    if (api && api->find_session) return api->find_session(session_id);
    return False;
}

static Bool api_get_schema_list(RimeApi* api, RimeSchemaList* schema_list) {
    if (api && api->get_schema_list) return api->get_schema_list(schema_list);
    return False;
}

static void api_free_schema_list(RimeApi* api, RimeSchemaList* schema_list) {
    if (api && api->free_schema_list) api->free_schema_list(schema_list);
}

static Bool api_select_schema(RimeApi* api, RimeSessionId session_id, const char* schema_id) {
    if (api && api->select_schema) return api->select_schema(session_id, schema_id);
    return False;
}

static Bool api_schema_open(RimeApi* api, const char* schema_id, RimeConfig* config) {
    if (api && api->schema_open) return api->schema_open(schema_id, config);
    return False;
}

static void api_config_close(RimeApi* api, RimeConfig* config) {
    if (api && api->config_close) api->config_close(config);
}

static Bool api_config_get_string(RimeApi* api, RimeConfig* config, const char* key, char* value, size_t buffer_size) {
    if (api && api->config_get_string) return api->config_get_string(config, key, value, buffer_size);
    return False;
}

static const char* api_config_get_cstring(RimeApi* api, RimeConfig* config, const char* key) {
    if (api && api->config_get_cstring) return api->config_get_cstring(config, key);
    return NULL;
}

static Bool api_config_begin_list(RimeApi* api, RimeConfigIterator* iterator, RimeConfig* config, const char* key) {
    if (api && api->config_begin_list) return api->config_begin_list(iterator, config, key);
    return False;
}

static Bool api_config_next(RimeApi* api, RimeConfigIterator* iterator) {
    if (api && api->config_next) return api->config_next(iterator);
    return False;
}

static void api_config_end(RimeApi* api, RimeConfigIterator* iterator) {
    if (api && api->config_end) api->config_end(iterator);
}

static Bool api_select_candidate_on_current_page(RimeApi* api, RimeSessionId session_id, size_t index) {
    if (api && api->select_candidate_on_current_page) return api->select_candidate_on_current_page(session_id, index);
    return False;
}

static Bool api_change_page(RimeApi* api, RimeSessionId session_id, Bool backward) {
    if (api && api->change_page) return api->change_page(session_id, backward);
    return False;
}

// The candidate list iterator walks the whole menu, across all pages.
static Bool api_candidate_list_begin(RimeApi* api, RimeSessionId session_id, RimeCandidateListIterator* iterator) {
    if (api && api->candidate_list_begin) return api->candidate_list_begin(session_id, iterator);
    return False;
}

static Bool api_candidate_list_next(RimeApi* api, RimeCandidateListIterator* iterator) {
    if (api && api->candidate_list_next) return api->candidate_list_next(iterator);
    return False;
}

static void api_candidate_list_end(RimeApi* api, RimeCandidateListIterator* iterator) {
    if (api && api->candidate_list_end) api->candidate_list_end(iterator);
}

static void api_set_option(RimeApi* api, RimeSessionId session_id, const char* option, Bool value) {
    if (api && api->set_option) api->set_option(session_id, option, value);
}

static Bool api_deploy(RimeApi* api) {
    if (api && api->deploy) return api->deploy();
    return False;
}

static void api_sync_user_data(RimeApi* api) {
    if (api && api->sync_user_data) api->sync_user_data();
}

static Bool api_start_maintenance(RimeApi* api, Bool full_check) {
    if (api && api->start_maintenance) return api->start_maintenance(full_check);
    return False;
}

static Bool api_is_maintenance_mode(RimeApi* api) {
    if (api && api->is_maintenance_mode) return api->is_maintenance_mode();
    return False;
}

static void api_join_maintenance_thread(RimeApi* api) {
    if (api && api->join_maintenance_thread) api->join_maintenance_thread();
}

static void api_destroy_session(RimeApi* api, RimeSessionId session_id) {
    if (api && api->destroy_session) api->destroy_session(session_id);
}

static Bool api_get_commit(RimeApi* api, RimeSessionId session_id, RimeCommit* commit) {
    if (api && api->get_commit) return api->get_commit(session_id, commit);
    return False;
}

static void api_free_commit(RimeApi* api, RimeCommit* commit) {
    if (api && api->free_commit) api->free_commit(commit);
}

static void api_finalize(RimeApi* api) {
    if (api && api->finalize) api->finalize();
}
*/
import "C"
import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"
)

// Engine wraps the librime API and manages a single Rime session.
type Engine struct {
	api         *C.RimeApi
	sessionID   C.RimeSessionId
	sharedDir   string
	userDir     string
	initialized bool
	mu          sync.Mutex

	// The settings of the session.  They are restored when the session has
	// to be created again, librime destroys all sessions when the user
	// data is synced.
	schemaID  string
	asciiMode bool

	// hadCandidates remembers whether the last processed key left a
	// candidate list on screen.  When the next consumed key empties it, a
	// select key has confirmed a candidate and the engine commits the
	// composition immediately (see ProcessKey).
	hadCandidates bool

	// The selection labels of the current schema, read from its
	// configuration (menu/alternative_select_labels or the characters of
	// menu/alternative_select_keys).  Cached per schema id.
	labelsSchema string
	labelsLoaded bool
	labels       []string

	// The number of candidates of the whole menu, across all pages.
	// Rime's menu.num_candidates only holds the candidates of the current
	// page, so the full list has to be walked with the candidate list
	// iterator.  The result is cached because it only changes when the
	// composition changes.
	totalCandidates int
	totalForPreedit string
}

// Config holds the paths needed to initialize the engine.
type Config struct {
	SharedDir string // e.g. /usr/share/rime-data
	UserDir   string // e.g. ~/.local/share/omarchy-rime/rime
}

// Schema represents a Rime input schema.
type Schema struct {
	SchemaID   string
	Name       string
	SchemaFile string
}

// Context represents the current composition state.
type Context struct {
	Composition Composition
	Menu        Menu
	Commit      string
	CommitLen   int
}

// Composition holds the preedit text and cursor position.
type Composition struct {
	Preedit   string
	CursorPos int
	SelStart  int
	SelEnd    int
}

// Menu holds the candidate list.
type Menu struct {
	Candidates      []Candidate
	Highlighted     int
	PageSize        int
	PageNo          int
	IsLastPage      bool
	SelectLabels    []string
	TotalCandidates int // total candidates across all pages
}

// Candidate represents a single candidate entry.
type Candidate struct {
	Text     string
	Comment  string
	Selected bool
}

// SessionStatus holds the current session status flags.
type SessionStatus struct {
	SchemaID      string
	SchemaName    string
	IsDisabled    bool
	IsComposing   bool
	IsASCIIMode   bool
	IsFullShape   bool
	IsSimplified  bool
	IsTraditional bool
	IsASCIIPunct  bool
}

// NewEngine creates a new Rime engine instance.
func NewEngine(cfg Config) (*Engine, error) {
	e := &Engine{
		sharedDir: cfg.SharedDir,
		userDir:   cfg.UserDir,
	}

	// Get the Rime API pointer
	e.api = C.rime_get_api()
	if e.api == nil {
		return nil, errors.New("librime not available: rime_get_api returned nil")
	}

	// Initialize the Rime environment
	sharedDirC := C.CString(e.sharedDir)
	defer C.free(unsafe.Pointer(sharedDirC))

	userDirC := C.CString(e.userDir)
	defer C.free(unsafe.Pointer(userDirC))

	// Create a traits struct with default values
	var traits C.RimeTraits
	C.rime_struct_init_traits(&traits)

	// Set the data directories in traits
	traits.shared_data_dir = sharedDirC
	traits.user_data_dir = userDirC
	traits.app_name = C.CString("omarchy-rime")
	defer C.free(unsafe.Pointer(traits.app_name))

	// Initialize the library first
	C.api_initialize(e.api, &traits)

	// Then setup with traits
	C.api_setup(e.api, &traits)

	// Start maintenance to load schemas and build data
	C.api_start_maintenance(e.api, C.Bool(1))

	// Wait for maintenance to complete
	for C.api_is_maintenance_mode(e.api) != 0 {
		runtime.Gosched()
	}
	C.api_join_maintenance_thread(e.api)

	e.initialized = true
	runtime.SetFinalizer(e, (*Engine).Close)

	return e, nil
}

// CreateSession creates a new Rime session.
func (e *Engine) CreateSession() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.createSession()
}

// createSession creates a new session and restores its settings (the lock
// must be held).
func (e *Engine) createSession() error {
	if !e.initialized {
		return errors.New("engine not initialized")
	}

	e.hadCandidates = false

	sessionID := C.api_create_session(e.api)
	if sessionID == 0 {
		return errors.New("failed to create Rime session")
	}

	e.sessionID = sessionID

	// A new session starts with the default settings, the schema and the
	// ASCII mode of the old session are restored.
	if e.schemaID != "" {
		schemaIDC := C.CString(e.schemaID)
		C.api_select_schema(e.api, e.sessionID, schemaIDC)
		C.free(unsafe.Pointer(schemaIDC))
	}

	if e.asciiMode {
		optionC := C.CString("ascii_mode")
		C.api_set_option(e.api, e.sessionID, optionC, 1)
		C.free(unsafe.Pointer(optionC))
	}

	return nil
}

// ensureSession makes sure that the session exists.  librime destroys all
// sessions when the user data is synced, a new one is created then.
func (e *Engine) ensureSession() error {
	if e.sessionID != 0 && C.api_find_session(e.api, e.sessionID) != 0 {
		return nil
	}

	e.sessionID = 0
	return e.createSession()
}

// ProcessKey processes a key event and returns the updated context.
// keyCode is the X11/Wayland keysym, mask is the modifier mask.
func (e *Engine) ProcessKey(keyCode uint32, mask uint32) (*Context, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.ensureSession(); err != nil {
		return nil, err
	}

	processed := C.api_process_key(e.api, e.sessionID, C.int(keyCode), C.int(translateXMask(mask)))
	if processed == 0 {
		return nil, nil // Key not consumed by Rime
	}

	ctx, err := e.getContext()
	if err != nil {
		return nil, err
	}

	// A select key (digit or alternative_select_keys) empties the candidate
	// list and leaves the chosen text in the composition, waiting for the
	// next key.  Commit it right away: waiting makes the selection look
	// like an extra code stuck to the composition until the next keystroke.
	// bopomofo users expect the candidate on screen as soon as they press
	// its select key.
	if e.hadCandidates && len(ctx.Menu.Candidates) == 0 && ctx.Composition.Preedit != "" {
		C.api_commit_composition(e.api, e.sessionID)
		e.hadCandidates = false
		return e.getContext()
	}
	e.hadCandidates = len(ctx.Menu.Candidates) > 0

	return ctx, nil
}

// CommitComposition commits the current composition.
func (e *Engine) CommitComposition() (*Context, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return nil, errors.New("no active session")
	}

	C.api_commit_composition(e.api, e.sessionID)
	e.hadCandidates = false
	return e.getContext()
}

// ClearComposition clears the current composition.
func (e *Engine) ClearComposition() (*Context, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return nil, errors.New("no active session")
	}

	C.api_clear_composition(e.api, e.sessionID)
	e.hadCandidates = false
	e.resetTotalCandidates()
	return e.getContext()
}

// GetContext retrieves the current context without processing a key.
func (e *Engine) GetContext() (*Context, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return nil, errors.New("no active session")
	}

	return e.getContext()
}

// SelectLabels returns the selection labels of the current schema, read from
// the schema configuration: menu/alternative_select_labels (a list of
// per-candidate labels), or the characters of menu/alternative_select_keys.
// Nil means the schema has none and the candidates are numbered 1..n.
//
// The result is cached per schema; Reload drops the cache because a
// deployment can change the configuration.
func (e *Engine) SelectLabels() ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.initialized {
		return nil, errors.New("engine not initialized")
	}
	if e.labelsLoaded && e.labelsSchema == e.schemaID {
		return e.labels, nil
	}

	labels := e.readSelectLabels(e.schemaID)
	e.labels = labels
	e.labelsSchema = e.schemaID
	e.labelsLoaded = true
	return labels, nil
}

// readSelectLabels reads the selection labels of a schema from its deployed
// configuration (must hold lock).
func (e *Engine) readSelectLabels(schemaID string) []string {
	if schemaID == "" {
		return nil
	}

	schemaIDC := C.CString(schemaID)
	defer C.free(unsafe.Pointer(schemaIDC))

	var config C.RimeConfig
	if C.api_schema_open(e.api, schemaIDC, &config) == 0 {
		return nil
	}
	defer C.api_config_close(e.api, &config)

	labelsKey := C.CString("menu/alternative_select_labels")
	defer C.free(unsafe.Pointer(labelsKey))
	keysKey := C.CString("menu/alternative_select_keys")
	defer C.free(unsafe.Pointer(keysKey))

	var labels []string

	// menu/alternative_select_labels: one label per candidate, as a list.
	var iterator C.RimeConfigIterator
	if C.api_config_begin_list(e.api, &iterator, &config, labelsKey) != 0 {
		for C.api_config_next(e.api, &iterator) != 0 {
			if value := C.api_config_get_cstring(e.api, &config, iterator.path); value != nil {
				labels = append(labels, C.GoString(value))
			}
		}
		C.api_config_end(e.api, &iterator)
	}
	if len(labels) > 0 {
		return labels
	}

	// menu/alternative_select_keys: one label per character ("asdfghjkl").
	var buffer [256]C.char
	if C.api_config_get_string(e.api, &config, keysKey, &buffer[0], C.size_t(len(buffer))) != 0 {
		for _, char := range C.GoString(&buffer[0]) {
			labels = append(labels, string(char))
		}
	}
	return labels
}

// cBool converts a Go bool to the librime Bool type.
func cBool(value bool) C.Bool {
	if value {
		return C.Bool(1)
	}
	return C.Bool(0)
}

// SelectCandidate picks the candidate at index (0-based) on the current page,
// as if the user had pressed its selection key.  When the selection completes
// the composition, the returned text has to be committed to the focused
// client; an empty string means the composition is still open.
//
// This is how the Quickshell bar widget commits a candidate that was clicked.
func (e *Engine) SelectCandidate(index int) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.initialized {
		return "", errors.New("engine not initialized")
	}
	if e.sessionID == 0 {
		return "", errors.New("no active session")
	}
	if index < 0 {
		return "", fmt.Errorf("invalid candidate index %d", index)
	}

	if C.api_select_candidate_on_current_page(e.api, e.sessionID, C.size_t(index)) == 0 {
		return "", fmt.Errorf("failed to select candidate %d", index)
	}
	return e.takeCommit()
}

// ChangePage turns the candidate page, as if the user had pressed PageDown
// (or PageUp for backward).
func (e *Engine) ChangePage(backward bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.initialized {
		return errors.New("engine not initialized")
	}
	if e.sessionID == 0 {
		return errors.New("no active session")
	}

	// Wheeling an empty page is a no-op, not an error: the bar sends the
	// wheel event without knowing whether anything is being composed.
	if status, err := e.getStatus(); err == nil && !status.IsComposing {
		return nil
	}

	if C.api_change_page(e.api, e.sessionID, cBool(backward)) != 0 {
		return nil
	}

	// Older librime builds have no change_page; the page keys do the same.
	key := C.uint(0xFF56)
	if backward {
		key = C.uint(0xFF55)
	}
	if C.api_process_key(e.api, e.sessionID, C.int(key), 0) == 0 {
		return fmt.Errorf("failed to change page (backward = %v)", backward)
	}
	return nil
}

// takeCommit drains the commit text of the session (must hold lock).
func (e *Engine) takeCommit() (string, error) {
	var commit C.RimeCommit
	C.rime_struct_init_commit(&commit)

	if C.api_get_commit(e.api, e.sessionID, &commit) == 0 {
		return "", nil
	}
	defer C.api_free_commit(e.api, &commit)

	if commit.text == nil {
		return "", nil
	}
	// A commit empties the composition: the candidate state starts over.
	e.hadCandidates = false
	return C.GoString(commit.text), nil
}

// TakeCommit returns the text that the engine committed since the last
// call and clears it.  An empty string means that nothing was committed.
func (e *Engine) TakeCommit() (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return "", errors.New("no active session")
	}

	var commit C.RimeCommit
	C.rime_struct_init_commit(&commit)

	if C.api_get_commit(e.api, e.sessionID, &commit) == 0 {
		return "", nil
	}
	defer C.api_free_commit(e.api, &commit)

	if commit.text == nil {
		return "", nil
	}
	// A commit empties the composition: the candidate state starts over.
	e.hadCandidates = false
	return C.GoString(commit.text), nil
}

// getContext retrieves the current context (must hold lock).
func (e *Engine) getContext() (*Context, error) {
	var ctx C.RimeContext
	C.rime_struct_init_context(&ctx)

	if C.api_get_context(e.api, e.sessionID, &ctx) == 0 {
		return nil, errors.New("failed to get context")
	}
	defer C.api_free_context(e.api, &ctx)

	return e.convertContext(&ctx), nil
}

// GetStatus retrieves the current session status.
func (e *Engine) GetStatus() (*SessionStatus, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.getStatus()
}

// getStatus retrieves the current session status (must hold lock).
func (e *Engine) getStatus() (*SessionStatus, error) {
	if e.sessionID == 0 {
		return nil, errors.New("no active session")
	}

	var status C.RimeStatus
	C.rime_struct_init_status(&status)

	if C.api_get_status(e.api, e.sessionID, &status) == 0 {
		return nil, errors.New("failed to get status")
	}
	// The status owns the strings of the schema, they have to be freed.
	defer C.api_free_status(e.api, &status)

	result := &SessionStatus{
		IsDisabled:    status.is_disabled != 0,
		IsComposing:   status.is_composing != 0,
		IsASCIIMode:   status.is_ascii_mode != 0,
		IsFullShape:   status.is_full_shape != 0,
		IsSimplified:  status.is_simplified != 0,
		IsTraditional: status.is_traditional != 0,
		IsASCIIPunct:  status.is_ascii_punct != 0,
	}

	if status.schema_id != nil {
		result.SchemaID = C.GoString(status.schema_id)
	}
	if status.schema_name != nil {
		result.SchemaName = C.GoString(status.schema_name)
	}

	// Remember the settings, they are restored when the session has to be
	// created again.
	e.schemaID = result.SchemaID
	e.asciiMode = result.IsASCIIMode

	return result, nil
}

// ListSchemas returns all available schemas.
func (e *Engine) ListSchemas() ([]Schema, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.listSchemas()
}

// listSchemas returns all available schemas (must hold lock).
func (e *Engine) listSchemas() ([]Schema, error) {
	if !e.initialized {
		return nil, errors.New("engine not initialized")
	}

	// RimeSchemaList does NOT have data_size member, so no RIME_STRUCT_INIT
	var list C.RimeSchemaList
	// Zero initialize
	list.size = 0
	list.list = nil

	if C.api_get_schema_list(e.api, &list) == 0 {
		return nil, errors.New("failed to get schema list")
	}
	defer C.api_free_schema_list(e.api, &list)

	n := int(list.size)
	schemas := make([]Schema, n)
	for i := 0; i < n; i++ {
		item := (*C.RimeSchemaListItem)(unsafe.Pointer(uintptr(unsafe.Pointer(list.list)) + uintptr(i)*unsafe.Sizeof(C.RimeSchemaListItem{})))
		schemas[i] = Schema{
			SchemaID: C.GoString(item.schema_id),
			Name:     C.GoString(item.name),
			// SchemaFile not available in this API version
		}
	}
	return schemas, nil
}

// SelectSchema switches to the specified schema.
func (e *Engine) SelectSchema(schemaID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return errors.New("no active session")
	}

	schemaIDC := C.CString(schemaID)
	defer C.free(unsafe.Pointer(schemaIDC))

	if C.api_select_schema(e.api, e.sessionID, schemaIDC) == 0 {
		return fmt.Errorf("failed to select schema: %s", schemaID)
	}

	e.schemaID = schemaID
	return nil
}

// SetOption sets a boolean option (e.g., ascii_mode, full_shape).
func (e *Engine) SetOption(option string, value bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return errors.New("no active session")
	}

	optionC := C.CString(option)
	defer C.free(unsafe.Pointer(optionC))

	val := C.int(0)
	if value {
		val = 1
	}

	C.api_set_option(e.api, e.sessionID, optionC, val)
	return nil
}

// ToggleASCII switches the session between the Chinese and the ASCII mode
// and reports the new state.  The state is read from the engine, so that
// the Wayland and the X11 backend stay in sync when they share a session.
func (e *Engine) ToggleASCII() (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID == 0 {
		return false, errors.New("no active session")
	}

	var status C.RimeStatus
	C.rime_struct_init_status(&status)
	if C.api_get_status(e.api, e.sessionID, &status) == 0 {
		return false, errors.New("failed to get status")
	}

	ascii := status.is_ascii_mode == 0

	optionC := C.CString("ascii_mode")
	defer C.free(unsafe.Pointer(optionC))

	val := C.int(0)
	if ascii {
		val = 1
	}
	C.api_set_option(e.api, e.sessionID, optionC, val)

	e.asciiMode = ascii

	return ascii, nil
}

// Deploy runs the deployment (rebuild user dictionary).
func (e *Engine) Deploy() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.initialized {
		return errors.New("engine not initialized")
	}

	// Use the deploy function which does the full deployment
	if C.api_deploy(e.api) == 0 {
		return errors.New("deployment failed")
	}
	return nil
}

// Reload runs the deployment again and recreates the session.
//
// The Qt console embeds librime too and deploys the same user directory in its
// own process.  This daemon keeps the deployed configuration in memory, so a
// schema added or removed by the console stays invisible here until the
// maintenance runs again.  The session is recreated afterwards because it
// still points at the components that were replaced by the deployment.
func (e *Engine) Reload() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.initialized {
		return errors.New("engine not initialized")
	}

	// Keep the settings of the current session; createSession restores them.
	if status, err := e.getStatus(); err == nil {
		e.schemaID = status.SchemaID
		e.asciiMode = status.IsASCIIMode
	}

	C.api_start_maintenance(e.api, C.Bool(1))
	for C.api_is_maintenance_mode(e.api) != 0 {
		runtime.Gosched()
	}
	C.api_join_maintenance_thread(e.api)

	// A schema the deployment removed must not keep the session on it; a new
	// session then starts from the default in user.yaml.
	if e.schemaID != "" {
		if schemas, err := e.listSchemas(); err == nil {
			found := false
			for _, schema := range schemas {
				if schema.SchemaID == e.schemaID {
					found = true
					break
				}
			}
			if !found {
				e.schemaID = ""
			}
		}
	}

	if e.sessionID != 0 {
		C.api_destroy_session(e.api, e.sessionID)
		e.sessionID = 0
	}

	// The deployment may have changed the schema configuration, the cached
	// selection labels have to be read again.
	e.labelsLoaded = false
	e.resetTotalCandidates()
	return e.createSession()
}

// SyncUserData syncs user data to disk.
//
// librime destroys all sessions when the user data is synced, so a new
// session is created afterwards and the schema and the ASCII mode of the
// old session are restored.
func (e *Engine) SyncUserData() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Remember the settings of the session before it is destroyed.
	if status, err := e.getStatus(); err == nil {
		e.schemaID = status.SchemaID
		e.asciiMode = status.IsASCIIMode
	}

	C.api_sync_user_data(e.api)

	// The maintenance runs in its own thread.
	C.api_join_maintenance_thread(e.api)

	// The sync destroyed the session, a new one is needed.
	e.sessionID = 0
	e.resetTotalCandidates()
	return e.ensureSession()
}

// Close cleans up the engine resources.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.sessionID != 0 {
		e.sessionID = 0
	}
	e.resetTotalCandidates()

	if e.initialized {
		C.api_finalize(e.api)
		e.initialized = false
	}
}

// menuTotalCandidates returns the number of candidates of the whole menu,
// across all pages.
//
// Rime's RimeMenu.num_candidates only holds the candidates of the current
// page (it never exceeds menu/page_size), so it cannot be used to compute
// the number of pages.  Two sources give the real total:
//
//   - on the last page every earlier page was full, so the page number and
//     the number of candidates on that page add up to the total;
//   - otherwise the full candidate list has to be walked with the candidate
//     list iterator (this is what fcitx5-rime does as well).
//
// The result of the walk is cached: the candidate list only changes when the
// composition changes.
func (e *Engine) menuTotalCandidates(preedit string, pageSize, pageNo, pageCands int, isLastPage bool) int {
	if isLastPage && pageSize > 0 {
		total := pageNo*pageSize + pageCands
		e.totalCandidates = total
		e.totalForPreedit = preedit
		return total
	}

	if e.totalCandidates > 0 && e.totalForPreedit == preedit {
		return e.totalCandidates
	}

	total := e.countCandidates()
	e.totalCandidates = total
	e.totalForPreedit = preedit
	return total
}

// countCandidates walks the whole candidate list of the current menu and
// returns the number of candidates in it.
func (e *Engine) countCandidates() int {
	if e.sessionID == 0 {
		return 0
	}

	var iter C.RimeCandidateListIterator
	if C.api_candidate_list_begin(e.api, e.sessionID, &iter) == 0 {
		return 0
	}
	defer C.api_candidate_list_end(e.api, &iter)

	count := 0
	for C.api_candidate_list_next(e.api, &iter) != 0 {
		count++
	}
	return count
}

// resetTotalCandidates forgets the cached candidate total.  It has to be
// called whenever the composition ends or the session is rebuilt.
func (e *Engine) resetTotalCandidates() {
	e.totalCandidates = 0
	e.totalForPreedit = ""
}

// convertContext converts a C RimeContext to Go Context.
func (e *Engine) convertContext(cctx *C.RimeContext) *Context {
	ctx := &Context{}

	// Composition
	if cctx.composition.length > 0 {
		ctx.Composition.Preedit = C.GoStringN(cctx.composition.preedit, C.int(cctx.composition.length))
		ctx.Composition.CursorPos = int(cctx.composition.cursor_pos)
		ctx.Composition.SelStart = int(cctx.composition.sel_start)
		ctx.Composition.SelEnd = int(cctx.composition.sel_end)
	}

	// Menu / Candidates
	if cctx.menu.num_candidates > 0 {
		pageSize := int(cctx.menu.page_size)
		pageNo := int(cctx.menu.page_no)
		pageCands := int(cctx.menu.num_candidates)
		isLastPage := cctx.menu.is_last_page != 0

		// menu.num_candidates only counts the candidates of the *current*
		// page, so the number of pages has to be derived from the size of
		// the whole menu.
		ctx.Menu.TotalCandidates = e.menuTotalCandidates(ctx.Composition.Preedit, pageSize, pageNo, pageCands, isLastPage)

		// The context's candidates array only contains the current page.
		n := pageSize
		if n > pageCands {
			n = pageCands
		}
		ctx.Menu.Candidates = make([]Candidate, n)
		ctx.Menu.Highlighted = int(cctx.menu.highlighted_candidate_index)
		ctx.Menu.PageSize = int(cctx.menu.page_size)
		ctx.Menu.PageNo = pageNo
		ctx.Menu.IsLastPage = isLastPage

		// Select labels - from context.select_labels (char**)
		if cctx.select_labels != nil {
			ctx.Menu.SelectLabels = make([]string, n)
			for i := 0; i < n; i++ {
				// select_labels is char**, so we need to dereference
				labelPtr := (**C.char)(unsafe.Pointer(uintptr(unsafe.Pointer(cctx.select_labels)) + uintptr(i)*unsafe.Sizeof(uintptr(0))))
				if labelPtr != nil && *labelPtr != nil {
					ctx.Menu.SelectLabels[i] = C.GoString(*labelPtr)
				} else {
					ctx.Menu.SelectLabels[i] = fmt.Sprintf("%d", i+1)
				}
			}
		}

		// Candidates - menu.candidates is RimeCandidate*
		for i := 0; i < n; i++ {
			cand := (*C.RimeCandidate)(unsafe.Pointer(uintptr(unsafe.Pointer(cctx.menu.candidates)) + uintptr(i)*unsafe.Sizeof(C.RimeCandidate{})))
			ctx.Menu.Candidates[i] = Candidate{
				Text:    C.GoString(cand.text),
				Comment: C.GoString(cand.comment),
			}
		}
	} else {
		// The menu is empty: the composition ended, the cached candidate
		// total belongs to it and must not be reused for the next one.
		e.resetTotalCandidates()
	}

	// Commit text
	if cctx.commit_text_preview != nil {
		ctx.Commit = C.GoString(cctx.commit_text_preview)
	}

	return ctx
}

// Key masks matching X11/Wayland key event modifiers.
//
// librime uses the X11 modifier layout (see RimeModifier in librime's
// key_table.h): Shift 1<<0, Lock 1<<1, Control 1<<2, Alt/Mod1 1<<3,
// Mod4 1<<6.  The one exception is Super: librime's KeyEvent::super() and
// the "Super" binding syntax use kSuperMask (1<<26), not the X Mod4 bit,
// so translateXMask moves the bit before the mask reaches RimeProcessKey.
const (
	MaskShift   = 1 << 0
	MaskLock    = 1 << 1
	MaskControl = 1 << 2
	MaskMod1    = 1 << 3  // Alt
	MaskMod2    = 1 << 4
	MaskMod3    = 1 << 5
	MaskMod4    = 1 << 6  // Super/Win as reported by X11 and Wayland
	MaskMod5    = 1 << 7
	MaskSuper   = 1 << 26 // librime's kSuperMask
	MaskRelease = 1 << 30 // librime's kReleaseMask
)

// translateXMask converts the X11 modifier mask the backends report into
// the mask librime expects.  Without this, Super+key would lose its
// modifier inside librime: the speller would treat Super+c as a plain c
// and swallow the shortcut instead of letting the backend forward it.
func translateXMask(mask uint32) uint32 {
	if mask&MaskMod4 != 0 {
		mask = mask&^MaskMod4 | MaskSuper
	}
	return mask
}
