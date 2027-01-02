package popupstyle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/omarchy/omarchy-rime-go/internal/barcfg"
)

func packed(r, g, b, a uint8) uint32 { return RGBA{r, g, b, a}.Packed() }

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const sampleColors = `
# Generated theme
mode = "light"
accent = "#556da3"
background = "#FFFFFF"
foreground = "#04001d"
red = "#5e4f81"
yellow = "#000f32"
`

const sampleShell = `
[bar]
background = "#FFFFFF"
text = "#04001d"
scale-with-font = true
size-horizontal = 26

[hyprland]
active-border = "#556da3"

[font]
base-size = 12

[spacing]
scale = 1.0
scale-with-font = true

[popups]
background = "#FFFFFF"
background-alpha = 1.0
text = "#04001d"
border = "hyprland.active-border"
border-alpha = 1.0
`

func TestLoadFilesTheme(t *testing.T) {
	dir := t.TempDir()
	colors := writeFile(t, dir, "colors.toml", sampleColors)
	themeShell := writeFile(t, dir, "shell.toml", sampleShell)
	userShell := writeFile(t, dir, "user-shell.toml", "[font]\nbase-size = 15\n")

	style := LoadFiles(colors, themeShell, userShell, barcfg.Config{}, 12)

	if style.Background != packed(0xff, 0xff, 0xff, 0xff) {
		t.Errorf("Background = %#x", style.Background)
	}
	if style.Border != packed(0x55, 0x6d, 0xa3, 0xff) {
		t.Errorf("Border = %#x", style.Border)
	}
	// base-size 15 -> fontScale 1.25 -> bar 26 * 1.25 = 32.5 -> 33
	if style.BarHeight != 33 {
		t.Errorf("BarHeight = %d, want 33", style.BarHeight)
	}
	// Style.space(2) = round(2 * 1.25) = round(2.5) = 3 (half up)
	if style.BorderWidth != 3 {
		t.Errorf("BorderWidth = %d, want 3", style.BorderWidth)
	}
	if style.FontSize != 15 || style.FontFamily != "monospace" {
		t.Errorf("font = %q %d", style.FontFamily, style.FontSize)
	}
	if style.Radius != 12 {
		t.Errorf("Radius = %d", style.Radius)
	}
	if style.Text != packed(0, 0, 0, 255) {
		t.Errorf("Text = %#x, want black", style.Text)
	}
	if style.Padding != 6 || style.ExtraWidth != 6 || style.Spacing != 8 || style.LabelGap != 3 {
		t.Errorf("layout constants = %+v", style)
	}
}

func TestBarConfigOverrides(t *testing.T) {
	dir := t.TempDir()
	colors := writeFile(t, dir, "colors.toml", sampleColors)
	themeShell := writeFile(t, dir, "shell.toml", sampleShell)
	userShell := filepath.Join(dir, "missing.toml")

	style := LoadFiles(colors, themeShell, userShell, barcfg.Config{
		FontFamily: "Noto Sans CJK TC",
		FontSize:   18,
	}, 0)
	if style.FontFamily != "Noto Sans CJK TC" || style.FontSize != 18 {
		t.Fatalf("bar overrides ignored: %q %d", style.FontFamily, style.FontSize)
	}
	if style.BarHeight != 26 {
		t.Errorf("BarHeight = %d, want 26", style.BarHeight)
	}
	if style.BorderWidth != 2 {
		t.Errorf("BorderWidth = %d, want 2", style.BorderWidth)
	}
}

func TestPopupsAlphaAndFallback(t *testing.T) {
	dir := t.TempDir()
	colors := writeFile(t, dir, "colors.toml", `
accent = "#112233"
background = "#000000"
foreground = "#abcdef"
`)
	// No [popups]: falls back to palette background / accent.
	shell := writeFile(t, dir, "shell.toml", "[font]\nbase-size = 12\n")
	style := LoadFiles(colors, shell, filepath.Join(dir, "none"), barcfg.Config{}, 0)
	if style.Background != packed(0, 0, 0, 0xff) {
		t.Errorf("fallback background = %#x", style.Background)
	}
	if style.Border != packed(0x11, 0x22, 0x33, 0xff) {
		t.Errorf("fallback border = %#x", style.Border)
	}

	// Alpha companions multiply the color alpha.
	shell2 := writeFile(t, dir, "shell2.toml", `
[popups]
background = "#FFFFFF"
background-alpha = 0.5
border = "#FF000080"
border-alpha = 0.5
`)
	style = LoadFiles(colors, shell2, filepath.Join(dir, "none"), barcfg.Config{}, 0)
	if style.Background != packed(0xff, 0xff, 0xff, 0x80) {
		t.Errorf("alpha background = %#x", style.Background)
	}
	if style.Border != packed(0xff, 0x00, 0x00, 0x40) {
		t.Errorf("alpha border = %#x", style.Border)
	}
}

func TestMissingFilesUseDefaults(t *testing.T) {
	dir := t.TempDir()
	style := LoadFiles(filepath.Join(dir, "none1"), filepath.Join(dir, "none2"), filepath.Join(dir, "none3"), barcfg.Config{}, -5)
	def := Default()
	if style.Background != def.Background || style.Border != def.Border || style.FontSize != def.FontSize || style.BarHeight != def.BarHeight || style.BorderWidth != def.BorderWidth {
		t.Fatalf("defaults mismatch: got %+v want %+v", style, def)
	}
	if style.Radius != 0 {
		t.Errorf("negative radius should clamp to 0, got %d", style.Radius)
	}
}

func TestParseColorToken(t *testing.T) {
	cases := []struct {
		in   string
		want uint32
		ok   bool
	}{
		{"#fff", 0xffffffff, true},
		{"#123456", 0x123456ff, true},
		{"#11223380", 0x11223380, true},
		{"rgb(255, 0, 128)", 0xff0080ff, true},
		{"rgba(255, 0, 128, 0.5)", 0xff008080, true},
		{"transparent", 0x00000000, true},
		{"bogus", 0, false},
	}
	for _, c := range cases {
		got, ok := parseColorToken(c.in)
		if ok != c.ok || (ok && got.Packed() != c.want) {
			t.Errorf("parseColorToken(%q) = %#x, %v; want %#x, %v", c.in, got.Packed(), ok, c.want, c.ok)
		}
	}
}
