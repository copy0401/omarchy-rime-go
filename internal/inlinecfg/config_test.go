package inlinecfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFile(t *testing.T) {
	cfg := Load(filepath.Join(t.TempDir(), "config.json"))
	if cfg.InlineMode != "" {
		t.Errorf("a missing file must yield an empty config, got %q", cfg.InlineMode)
	}
}

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	if err := Save(path, Config{InlineMode: Preview}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	cfg := Load(path)
	if cfg.InlineMode != Preview {
		t.Errorf("InlineMode = %q, want %q", cfg.InlineMode, Preview)
	}
}

func TestLoadCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Load(path)
	if cfg.InlineMode != "" {
		t.Errorf("a corrupt file must yield an empty config, got %q", cfg.InlineMode)
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		Off:         Off,
		Preview:     Preview,
		Composition: Composition,
		"":          Composition,
		"true":      Composition,
		"bogus":     Composition,
		"OFF":       Composition, // unknown until normalized; callers lowercase first
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
