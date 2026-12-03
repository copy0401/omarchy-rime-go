package fcitx

import (
	"errors"
	"testing"
	"time"
)

type fakeBackend struct {
	schemas  []Schema
	current  string
	selected []string
	err      error
	calls    int
}

func (f *fakeBackend) Schemas() ([]Schema, error) {
	f.calls++
	return f.schemas, f.err
}

func (f *fakeBackend) CurrentSchema() (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	for _, schema := range f.schemas {
		if schema.ID == f.current {
			return schema.ID, schema.Name, nil
		}
	}
	return f.current, "", nil
}

func (f *fakeBackend) SelectSchema(id string) error {
	if f.err != nil {
		return f.err
	}
	f.selected = append(f.selected, id)
	f.current = id
	return nil
}

func newFake() *fakeBackend {
	return &fakeBackend{
		schemas: []Schema{
			{ID: "luna_pinyin", Name: "朙月拼音"},
			{ID: "cangjie5", Name: "五代倉頡"},
			{ID: "my_schema", Name: "我的方案"},
		},
		current: "luna_pinyin",
	}
}

func TestShortLabel(t *testing.T) {
	tests := []struct {
		id, name, want string
	}{
		{"luna_pinyin", "朙月拼音", "拼"},
		{"luna_pinyin_simp", "简体", "简"},
		{"cangjie5", "五代倉頡", "倉"},
		{"wubi86", "五筆", "五"},
		{"my_schema", "我的方案", "我"},
		{"", "方案", "方"},
	}
	for _, test := range tests {
		if got := ShortLabel(test.id, test.name); got != test.want {
			t.Errorf("ShortLabel(%q, %q) = %q, want %q", test.id, test.name, got, test.want)
		}
	}
}

func TestInputMethodGroupInfo(t *testing.T) {
	c := NewController(newFake())

	group, methods, err := c.InputMethodGroupInfo(GroupName)
	if err != nil {
		t.Fatalf("InputMethodGroupInfo: %v", err)
	}
	if group != GroupName {
		t.Errorf("group = %q, want %q", group, GroupName)
	}
	if len(methods) != 3 {
		t.Fatalf("len(methods) = %d, want 3", len(methods))
	}
	if methods[0].UniqueName != "luna_pinyin" || methods[1].UniqueName != "cangjie5" {
		t.Errorf("methods = %v", methods)
	}
}

func TestCurrentInputMethodInfo(t *testing.T) {
	c := NewController(newFake())

	id, name, _, _, label, language, _, _, _, _, err := c.CurrentInputMethodInfo()
	if err != nil {
		t.Fatalf("CurrentInputMethodInfo: %v", err)
	}

	// The shell reads index 0 for the id, 1 for the name, 4 for the label
	// and 5 for the language, so keep the order stable.
	if id != "luna_pinyin" {
		t.Errorf("UniqueName = %q", id)
	}
	if name != "朙月拼音" {
		t.Errorf("Name = %q", name)
	}
	if label != "拼" {
		t.Errorf("Label = %q, want 拼", label)
	}
	if language != "zh" {
		t.Errorf("Language = %q, want zh", language)
	}
}

func TestAvailableInputMethods(t *testing.T) {
	c := NewController(newFake())

	methods, err := c.AvailableInputMethods()
	if err != nil {
		t.Fatalf("AvailableInputMethods: %v", err)
	}
	if len(methods) != 3 {
		t.Fatalf("len(methods) = %d, want 3", len(methods))
	}
	if methods[2].UniqueName != "my_schema" || methods[2].Label != "我" {
		t.Errorf("methods[2] = %+v", methods[2])
	}
}

func TestSetCurrentIM(t *testing.T) {
	backend := newFake()
	c := NewController(backend)

	if err := c.SetCurrentIM("cangjie5"); err != nil {
		t.Fatalf("SetCurrentIM: %v", err)
	}
	if len(backend.selected) != 1 || backend.selected[0] != "cangjie5" {
		t.Errorf("selected = %v", backend.selected)
	}

	id, _, _, _, _, _, _, _, _, _, err := c.CurrentInputMethodInfo()
	if err != nil {
		t.Fatalf("CurrentInputMethodInfo: %v", err)
	}
	if id != "cangjie5" {
		t.Errorf("UniqueName = %q, want cangjie5", id)
	}

	if err := c.SetCurrentIM("nope"); err == nil {
		t.Error("SetCurrentIM accepted an unknown schema")
	}
}

func TestSchemaListIsCached(t *testing.T) {
	backend := newFake()
	c := NewController(backend)

	if _, _, err := c.InputMethodGroupInfo(GroupName); err != nil {
		t.Fatalf("InputMethodGroupInfo: %v", err)
	}
	if _, err := c.AvailableInputMethods(); err != nil {
		t.Fatalf("AvailableInputMethods: %v", err)
	}
	if backend.calls != 1 {
		t.Errorf("Schemas called %d times, want 1", backend.calls)
	}

	// A switch invalidates the cache.
	if err := c.SetCurrentIM("cangjie5"); err != nil {
		t.Fatalf("SetCurrentIM: %v", err)
	}
	if _, err := c.AvailableInputMethods(); err != nil {
		t.Fatalf("AvailableInputMethods: %v", err)
	}
	if backend.calls != 2 {
		t.Errorf("Schemas called %d times after the switch, want 2", backend.calls)
	}

	// Advance the clock past the cache lifetime.
	c.mu.Lock()
	c.loaded = time.Now().Add(-2 * schemaCache)
	c.mu.Unlock()
	if _, err := c.AvailableInputMethods(); err != nil {
		t.Fatalf("AvailableInputMethods: %v", err)
	}
	if backend.calls != 3 {
		t.Errorf("Schemas called %d times after expiry, want 3", backend.calls)
	}
}

func TestBackendErrorIsReported(t *testing.T) {
	backend := newFake()
	backend.err = errors.New("librime is gone")
	c := NewController(backend)

	if _, _, err := c.InputMethodGroupInfo(GroupName); err == nil {
		t.Error("InputMethodGroupInfo hid the backend error")
	}
	if err := c.SetCurrentIM("cangjie5"); err == nil {
		t.Error("SetCurrentIM hid the backend error")
	}
	if _, err := c.AvailableInputMethods(); err == nil {
		t.Error("AvailableInputMethods hid the backend error")
	}
}
