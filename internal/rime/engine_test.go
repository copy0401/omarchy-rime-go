package rime

import (
	"os"
	"path/filepath"
	"testing"
)

// newTestEngine creates an engine with an isolated user directory.
func newTestEngine(t *testing.T) *Engine {
	t.Helper()

	sharedDir := "/usr/share/rime-data"
	if _, err := os.Stat(sharedDir); err != nil {
		t.Skipf("the shared Rime data directory is not available: %v", err)
	}

	userDir := filepath.Join(t.TempDir(), "rime")

	engine, err := NewEngine(Config{SharedDir: sharedDir, UserDir: userDir})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	t.Cleanup(engine.Close)

	if err := engine.CreateSession(); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	return engine
}

func TestListSchemas(t *testing.T) {
	engine := newTestEngine(t)

	schemas, err := engine.ListSchemas()
	if err != nil {
		t.Fatalf("ListSchemas: %v", err)
	}
	if len(schemas) == 0 {
		t.Fatal("ListSchemas returned no schemas")
	}

	found := false
	for _, schema := range schemas {
		if schema.SchemaID == "luna_pinyin" {
			found = true
			if schema.Name == "" {
				t.Error("the luna_pinyin schema has no name")
			}
		}
	}
	if !found {
		t.Error("the luna_pinyin schema is missing")
	}
}

func TestProcessKeyComposesChinese(t *testing.T) {
	engine := newTestEngine(t)

	for _, letter := range []uint32{'n', 'i', 'h', 'a', 'o'} {
		ctx, err := engine.ProcessKey(letter, 0)
		if err != nil {
			t.Fatalf("ProcessKey(%q): %v", letter, err)
		}
		if ctx == nil {
			t.Fatalf("the key %q was not consumed", letter)
		}
	}

	ctx, err := engine.GetContext()
	if err != nil {
		t.Fatalf("GetContext: %v", err)
	}
	if ctx.Composition.Preedit == "" {
		t.Error("the composition is empty")
	}
	if len(ctx.Menu.Candidates) == 0 {
		t.Fatal("the candidate list is empty")
	}
	if ctx.Menu.Candidates[0].Text != "你好" {
		t.Errorf("the first candidate is %q, want %q", ctx.Menu.Candidates[0].Text, "你好")
	}
}

func TestProcessKeySpaceCommits(t *testing.T) {
	engine := newTestEngine(t)

	for _, letter := range []uint32{'n', 'i', 'h', 'a', 'o'} {
		if _, err := engine.ProcessKey(letter, 0); err != nil {
			t.Fatalf("ProcessKey: %v", err)
		}
	}

	if _, err := engine.ProcessKey(0x20, 0); err != nil {
		t.Fatalf("ProcessKey(space): %v", err)
	}

	commit, err := engine.TakeCommit()
	if err != nil {
		t.Fatalf("TakeCommit: %v", err)
	}
	if commit != "你好" {
		t.Errorf("the committed text is %q, want %q", commit, "你好")
	}

	// The commit is only reported once.
	commit, err = engine.TakeCommit()
	if err != nil {
		t.Fatalf("TakeCommit: %v", err)
	}
	if commit != "" {
		t.Errorf("the second TakeCommit returned %q, want an empty string", commit)
	}
}

func TestProcessKeyNotConsumed(t *testing.T) {
	engine := newTestEngine(t)

	// A function key is not part of the composition.
	ctx, err := engine.ProcessKey(0xff1b, 0) // Escape
	if err != nil {
		t.Fatalf("ProcessKey: %v", err)
	}
	if ctx != nil {
		t.Error("the escape key should not be consumed")
	}
}

func TestSetOptionASCIIMode(t *testing.T) {
	engine := newTestEngine(t)

	status, err := engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if status.IsASCIIMode {
		t.Fatal("the session starts in the ASCII mode")
	}

	if err := engine.SetOption("ascii_mode", true); err != nil {
		t.Fatalf("SetOption: %v", err)
	}

	status, err = engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if !status.IsASCIIMode {
		t.Error("the session should be in the ASCII mode")
	}

	// In the ASCII mode the letters are not consumed.
	ctx, err := engine.ProcessKey('a', 0)
	if err != nil {
		t.Fatalf("ProcessKey: %v", err)
	}
	if ctx != nil {
		t.Error("the letter should not be consumed in the ASCII mode")
	}
}

func TestToggleASCII(t *testing.T) {
	engine := newTestEngine(t)

	ascii, err := engine.ToggleASCII()
	if err != nil {
		t.Fatalf("ToggleASCII: %v", err)
	}
	if !ascii {
		t.Error("the first toggle should switch the ASCII mode on")
	}

	status, err := engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if !status.IsASCIIMode {
		t.Error("the session should be in the ASCII mode")
	}

	ascii, err = engine.ToggleASCII()
	if err != nil {
		t.Fatalf("ToggleASCII: %v", err)
	}
	if ascii {
		t.Error("the second toggle should switch the ASCII mode off")
	}

	status, err = engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if status.IsASCIIMode {
		t.Error("the session should be back in the Chinese mode")
	}
}

// TestSyncUserDataKeepsTheSession makes sure that the session survives the
// sync of the user data.  librime destroys all sessions with the sync, a
// new one has to be created afterwards.
func TestSyncUserDataKeepsTheSession(t *testing.T) {
	engine := newTestEngine(t)

	status, err := engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	schemaID := status.SchemaID
	if schemaID == "" {
		t.Fatal("the session has no schema")
	}

	if err := engine.SyncUserData(); err != nil {
		t.Fatalf("SyncUserData: %v", err)
	}

	status, err = engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus after the sync: %v", err)
	}
	if status.SchemaID != schemaID {
		t.Errorf("the schema is %q after the sync, want %q", status.SchemaID, schemaID)
	}

	// The keys have to be consumed by the engine again.
	for _, letter := range []uint32{'n', 'i', 'h', 'a', 'o'} {
		ctx, err := engine.ProcessKey(letter, 0)
		if err != nil {
			t.Fatalf("ProcessKey(%q): %v", letter, err)
		}
		if ctx == nil {
			t.Fatalf("the key %q was not consumed", letter)
		}
	}
}

// TestSyncUserDataKeepsTheASCIIMode makes sure that the ASCII mode is
// restored when the session is created again.
func TestSyncUserDataKeepsTheASCIIMode(t *testing.T) {
	engine := newTestEngine(t)

	if _, err := engine.ToggleASCII(); err != nil {
		t.Fatalf("ToggleASCII: %v", err)
	}

	if err := engine.SyncUserData(); err != nil {
		t.Fatalf("SyncUserData: %v", err)
	}

	status, err := engine.GetStatus()
	if err != nil {
		t.Fatalf("GetStatus after the sync: %v", err)
	}
	if !status.IsASCIIMode {
		t.Error("the session should still be in the ASCII mode")
	}
}

// The number of candidates Rime reports in menu.num_candidates only covers
// the current page, so the total (and with it the number of pages) has to be
// derived from the whole candidate list.
func TestTotalCandidatesCoverAllPages(t *testing.T) {
	engine := newTestEngine(t)

	for _, letter := range []uint32{'n', 'i', 'h', 'a', 'o'} {
		if _, err := engine.ProcessKey(letter, 0); err != nil {
			t.Fatalf("ProcessKey(%q): %v", letter, err)
		}
	}

	ctx, err := engine.GetContext()
	if err != nil {
		t.Fatalf("GetContext: %v", err)
	}
	if ctx.Menu.PageSize <= 0 {
		t.Fatalf("the menu has no page size: %+v", ctx.Menu)
	}
	if len(ctx.Menu.Candidates) == 0 {
		t.Fatal("the candidate list is empty")
	}
	if ctx.Menu.TotalCandidates < len(ctx.Menu.Candidates) {
		t.Errorf("the total %d is smaller than the %d candidates of the current page",
			ctx.Menu.TotalCandidates, len(ctx.Menu.Candidates))
	}

	pages := (ctx.Menu.TotalCandidates + ctx.Menu.PageSize - 1) / ctx.Menu.PageSize
	if pages < 2 {
		t.Errorf("the menu has %d candidates, %d per page, but only %d page(s)",
			ctx.Menu.TotalCandidates, ctx.Menu.PageSize, pages)
	}

	// Walking to the last page has to report the same total.
	total := ctx.Menu.TotalCandidates
	for i := 0; i < pages+1 && !ctx.Menu.IsLastPage; i++ {
		if err := engine.ChangePage(false); err != nil {
			t.Fatalf("ChangePage: %v", err)
		}
		ctx, err = engine.GetContext()
		if err != nil {
			t.Fatalf("GetContext: %v", err)
		}
	}
	if !ctx.Menu.IsLastPage {
		t.Fatal("the last page was not reached")
	}
	if ctx.Menu.TotalCandidates != total {
		t.Errorf("the total on the last page is %d, want %d", ctx.Menu.TotalCandidates, total)
	}
}

func TestSelectLabelsFromSchemaConfig(t *testing.T) {
	engine := newTestEngine(t)

	// bopomofo_tw ships menu/alternative_select_keys: ABCDEFGHIJ.
	if err := engine.SelectSchema("bopomofo_tw"); err != nil {
		t.Fatalf("SelectSchema: %v", err)
	}

	labels, err := engine.SelectLabels()
	if err != nil {
		t.Fatalf("SelectLabels: %v", err)
	}
	if len(labels) == 0 || labels[0] != "A" {
		t.Fatalf("SelectLabels = %v, want it to start with A", labels)
	}

	// A schema without alternative keys or labels numbers the candidates:
	// the engine reports no labels at all.
	if err := engine.SelectSchema("luna_pinyin"); err != nil {
		t.Fatalf("SelectSchema: %v", err)
	}
	labels, err = engine.SelectLabels()
	if err != nil {
		t.Fatalf("SelectLabels: %v", err)
	}
	if labels != nil {
		t.Fatalf("SelectLabels = %v, want none for luna_pinyin", labels)
	}
}

func TestSelectLabelsFollowsTheDeployment(t *testing.T) {
	engine := newTestEngine(t)

	if err := engine.SelectSchema("luna_pinyin"); err != nil {
		t.Fatalf("SelectSchema: %v", err)
	}
	if labels, err := engine.SelectLabels(); err != nil || labels != nil {
		t.Fatalf("SelectLabels = %v (%v), want none", labels, err)
	}

	// A patch gives the schema alternative select keys; the deployment has
	// to run before the new labels show up.
	userDir := engine.userDir
	patch := "patch:\n  menu/alternative_select_keys: qwerty\n"
	if err := os.WriteFile(filepath.Join(userDir, "luna_pinyin.custom.yaml"), []byte(patch), 0644); err != nil {
		t.Fatalf("write the patch: %v", err)
	}
	if err := engine.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	labels, err := engine.SelectLabels()
	if err != nil {
		t.Fatalf("SelectLabels: %v", err)
	}
	if len(labels) != 6 || labels[0] != "q" {
		t.Fatalf("SelectLabels = %v, want q w e r t y", labels)
	}
}
