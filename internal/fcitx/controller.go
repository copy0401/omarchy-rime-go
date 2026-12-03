// Package fcitx exposes the Rime schemas through the D-Bus controller
// interface that Omarchy's Quickshell bar speaks to.
//
// Omarchy's shell does not have a Waybar-style custom module.  Its keyboard
// widget reads the input method state from fcitx5 over D-Bus, and Super + I
// cycles the input methods through the same interface.  Publishing the same
// object from the omarchy-rime daemon means the stock widget shows the active
// schema and the stock shortcut switches it, without patching the shell.
package fcitx

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	// BusName is the well-known name fcitx5 owns.  The shell's indicator
	// connects to it, so omarchy-rime has to take it over.
	BusName = "org.fcitx.Fcitx5"
	// ObjectPath is the controller object the indicator calls.
	ObjectPath = "/controller"
	// Interface is the controller interface name.
	Interface = "org.fcitx.Fcitx.Controller1"
	// GroupName is the single input method group we advertise.
	GroupName = "rime"
)

// ErrNameTaken reports that another input method (usually fcitx5) still owns
// the D-Bus name.  The daemon keeps running either way; only the Quickshell
// schema indicator and Super + I stay with the other input method.
var ErrNameTaken = errors.New("the fcitx D-Bus name is already taken")

// Schema is the subset of a Rime schema the controller needs.
type Schema struct {
	ID   string
	Name string
}

// Backend is the Rime engine surface used by the controller.
type Backend interface {
	Schemas() ([]Schema, error)
	CurrentSchema() (id, name string, err error)
	SelectSchema(id string) error
}

// Controller implements org.fcitx.Fcitx.Controller1 for the Rime schemas.
type Controller struct {
	backend Backend

	mu      sync.Mutex
	schemas []Schema
	loaded  time.Time
}

// NewController creates a controller for backend.
func NewController(backend Backend) *Controller {
	return &Controller{backend: backend}
}

// Serve requests the D-Bus name and exports the controller.  It returns
// ErrNameTaken when another service owns the name.  The connection is released
// when ctx is cancelled.
func (c *Controller) Serve(ctx context.Context, busName string) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}

	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		conn.Close()
		return fmt.Errorf("request %s: %w", busName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		return ErrNameTaken
	}

	if err := conn.Export(c, ObjectPath, Interface); err != nil {
		conn.ReleaseName(busName)
		conn.Close()
		return fmt.Errorf("export %s: %w", Interface, err)
	}

	go func() {
		<-ctx.Done()
		_, _ = conn.ReleaseName(busName)
		conn.Close()
	}()

	return nil
}

// schemaCache is how long ListSchemas is reused.  The schema list changes only
// after a deployment, and the indicator calls these methods on a timer.
const schemaCache = 5 * time.Second

// listSchemas returns the cached schema list when possible.
func (c *Controller) listSchemas() ([]Schema, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.schemas) > 0 && time.Since(c.loaded) < schemaCache {
		return c.schemas, nil
	}

	schemas, err := c.backend.Schemas()
	if err != nil {
		return nil, err
	}
	c.schemas = schemas
	c.loaded = time.Now()
	return schemas, nil
}

// InvalidateSchemas drops the cached schema list.  The daemon calls it after a
// redeploy so the next indicator poll sees the new list instead of waiting for
// the cache to expire.
func (c *Controller) InvalidateSchemas() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.schemas = nil
	c.loaded = time.Time{}
}

func (c *Controller) findSchema(id string) (Schema, bool) {
	schemas, err := c.listSchemas()
	if err != nil {
		return Schema{}, false
	}
	for _, schema := range schemas {
		if schema.ID == id {
			return schema, true
		}
	}
	return Schema{}, false
}

// GroupMethod is one schema in InputMethodGroupInfo (a(ss)).
type GroupMethod struct {
	UniqueName string
	Layout     string
}

// AvailableMethod is the AvailableInputMethods element (a(ssssssb)).
//
// The shell's indicator uses the same field positions it uses on
// CurrentInputMethodInfo, so Label is placed at index 4 and Language at 5.
type AvailableMethod struct {
	UniqueName string
	Name       string
	Icon       string
	Layout     string
	Label      string
	Language   string
	Preferred  bool
}

// CurrentInputMethodGroup returns the advertised group name.
func (c *Controller) CurrentInputMethodGroup() (string, *dbus.Error) {
	return GroupName, nil
}

// InputMethodGroups returns the list of groups.  omarchy-rime exposes one.
func (c *Controller) InputMethodGroups() ([]string, *dbus.Error) {
	return []string{GroupName}, nil
}

// InputMethodGroupInfo returns the schemas in the group as (id, layout) pairs.
func (c *Controller) InputMethodGroupInfo(group string) (string, []GroupMethod, *dbus.Error) {
	schemas, err := c.listSchemas()
	if err != nil {
		return group, nil, dbus.MakeFailedError(err)
	}

	methods := make([]GroupMethod, 0, len(schemas))
	for _, schema := range schemas {
		methods = append(methods, GroupMethod{UniqueName: schema.ID})
	}
	return group, methods, nil
}

// CurrentInputMethodInfo returns the active schema in fcitx's field order:
// (id, name, icon, layout, label, language, addon, configurable,
// configurable addon, properties).  The shell's indicator reads fields 0, 1,
// 4 and 5, so the order has to stay stable.
//
// The values are returned separately rather than as a struct: a single
// struct return would be wrapped into another struct on the wire.
func (c *Controller) CurrentInputMethodInfo() (string, string, string, string, string, string, string, bool, string, map[string]dbus.Variant, *dbus.Error) {
	id, name, err := c.backend.CurrentSchema()
	if err != nil {
		return "", "", "", "", "", "", "", false, "", nil, dbus.MakeFailedError(err)
	}

	schema := Schema{ID: id, Name: name}
	if found, ok := c.findSchema(id); ok {
		schema = found
	}

	return schema.ID, schema.Name, "", "", ShortLabel(schema.ID, schema.Name),
		"zh", "", false, "", map[string]dbus.Variant{}, nil
}

// CurrentInputMethod returns the active schema id.
func (c *Controller) CurrentInputMethod() (string, *dbus.Error) {
	id, _, err := c.backend.CurrentSchema()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return id, nil
}

// AvailableInputMethods lists every schema.
func (c *Controller) AvailableInputMethods() ([]AvailableMethod, *dbus.Error) {
	schemas, err := c.listSchemas()
	if err != nil {
		return nil, dbus.MakeFailedError(err)
	}

	methods := make([]AvailableMethod, 0, len(schemas))
	for _, schema := range schemas {
		methods = append(methods, AvailableMethod{
			UniqueName: schema.ID,
			Name:       schema.Name,
			Label:      ShortLabel(schema.ID, schema.Name),
			Language:   "zh",
		})
	}
	return methods, nil
}

// SetCurrentIM switches the Rime schema.  The shell calls it when Super + I
// or a click on the keyboard widget picks another method.
func (c *Controller) SetCurrentIM(uniqueName string) *dbus.Error {
	if _, ok := c.findSchema(uniqueName); !ok {
		// Selecting an unknown schema would silently keep the old one;
		// report it so a stale client is visible in the journal.
		return dbus.MakeFailedError(fmt.Errorf("unknown schema %q", uniqueName))
	}

	if err := c.backend.SelectSchema(uniqueName); err != nil {
		return dbus.MakeFailedError(err)
	}

	log.Printf("Quickshell switched to schema %s", uniqueName)
	c.mu.Lock()
	c.loaded = time.Time{}
	c.mu.Unlock()
	return nil
}

// ShortLabel is the one or two character badge the bar shows for a schema.
func ShortLabel(id, name string) string {
	if label, ok := schemaLabels[id]; ok {
		return label
	}
	for key, label := range schemaLabels {
		if len(id) > len(key) && id[:len(key)] == key {
			return label
		}
	}
	for _, r := range name {
		return string(r)
	}
	// Unknown schema without a name: fall back to the first rune of the id.
	for _, r := range id {
		return string(r)
	}
	return ""
}

var schemaLabels = map[string]string{
	"luna_pinyin":         "拼",
	"luna_pinyin_simp":    "简",
	"luna_pinyin_fluency": "拼",
	"luna_pinyin_tw":      "拼",
	"bopomofo":            "注",
	"bopomofo_tw":         "注",
	"bopomofo_express":    "注",
	"cangjie5":            "倉",
	"cangjie3":            "倉",
	"quick5":              "速",
	"quick3":              "速",
	"wubi86":              "五",
	"wubi98":              "五",
	"zhengma":             "鄭",
	"double_pinyin":       "雙",
	"double_pinyin_flypy": "雙",
	"double_pinyin_mspy":  "雙",
	"double_pinyin_abc":   "雙",
	"double_pinyin_pyjj":  "雙",
	"terra_pinyin":        "地",
	"stroke":              "筆",
	"emoji":               "絵",
	"pinyin_simp":         "拼",
	"pinyin_tw":           "拼",
	"jyutping":            "粵",
	"ipa_xsampa":          "音",
	"ipa_yunlong":         "音",
}
