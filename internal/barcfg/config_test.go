package barcfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeMode(t *testing.T) {
	cases := map[string]string{
		"":         ModeBar,
		"bar":      ModeBar,
		"docked":   ModeDocked,
		"top":      ModeTop,
		"floating": ModeFloating,
		"caret":    ModeCaret,
		"none":     ModeNone,
		"bogus":    ModeBar,
	}
	for in, want := range cases {
		if got := NormalizeMode(in); got != want {
			t.Errorf("NormalizeMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bar.json")
	if err := os.WriteFile(path, []byte(`{
		"candidateWindow": "caret",
		"fontFamily": "Noto Sans CJK TC",
		"fontSize": 18
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := Load(path)
	if cfg.CandidateWindow != ModeCaret || cfg.FontFamily != "Noto Sans CJK TC" || cfg.FontSize != 18 {
		t.Fatalf("Load = %+v", cfg)
	}
}

func TestLoadMissingAndInvalid(t *testing.T) {
	if cfg := Load(filepath.Join(t.TempDir(), "missing.json")); cfg != (Config{}) {
		t.Fatalf("missing file = %+v", cfg)
	}

	path := filepath.Join(t.TempDir(), "bar.json")
	if err := os.WriteFile(path, []byte(`{"candidateWindow":"bogus"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg := Load(path); cfg.CandidateWindow != ModeBar {
		t.Fatalf("invalid mode = %+v", cfg)
	}
}
