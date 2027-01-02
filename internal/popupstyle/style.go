// Package popupstyle resolves the visual settings of the native caret
// candidate popup (the candidate window the daemon draws on the Wayland
// input-method popup surface) from the same sources the Quickshell bar widget
// uses:
//
//   - ~/.config/omarchy-rime-go/bar.json (font family and size overrides)
//   - ~/.local/state/omarchy/current/theme/colors.toml and shell.toml
//   - ~/.config/omarchy/shell.toml (machine-level shell.toml overrides)
//   - Hyprland's decoration:rounding option (corner radius)
//
// The layout constants (padding, spacing, extra width, label gap) mirror the
// candidate card in configs/quickshell/copy0401.rime-go/BarWidget.qml so the
// native popup and the widget look identical.
package popupstyle

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/omarchy/omarchy-rime-go/internal/barcfg"
)

// RGBA is a straight (non-premultiplied) 8-bit color.
type RGBA struct {
	R, G, B, A uint8
}

// Packed returns the color as 0xRRGGBBAA.
func (c RGBA) Packed() uint32 {
	return uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
}

// Style is the resolved popup appearance. Colors are packed 0xRRGGBBAA.
type Style struct {
	FontFamily  string
	FontSize    int
	BarHeight   int
	Padding     int
	ExtraWidth  int
	Spacing     int
	LabelGap    int
	BorderWidth int
	Radius      int
	Background  uint32
	Border      uint32
	Text        uint32
}

// Default returns the fallback style matching Omarchy's default theme.
func Default() Style {
	pal := defaultPalette()
	return Style{
		FontFamily:  "monospace",
		FontSize:    12,
		BarHeight:   26,
		Padding:     6,
		ExtraWidth:  6,
		Spacing:     8,
		LabelGap:    3,
		BorderWidth: 2,
		Radius:      0,
		Background:  pal.background.Packed(),
		Border:      pal.accent.Packed(),
		Text:        RGBA{0, 0, 0, 255}.Packed(),
	}
}

// Load resolves the style from the user's real configuration files.
func Load(bar barcfg.Config, radius int) Style {
	home, _ := os.UserHomeDir()
	themeDir := filepath.Join(home, ".local", "state", "omarchy", "current", "theme")
	userShell := filepath.Join(home, ".config", "omarchy", "shell.toml")
	return LoadFiles(
		filepath.Join(themeDir, "colors.toml"),
		filepath.Join(themeDir, "shell.toml"),
		userShell,
		bar,
		radius,
	)
}

// LoadFiles resolves the style from explicit files. Missing or unreadable
// files are treated as empty; the defaults fill the gaps.
func LoadFiles(colorsPath, themeShellPath, userShellPath string, bar barcfg.Config, radius int) Style {
	colorsRaw, _ := os.ReadFile(colorsPath)
	themeRaw, _ := os.ReadFile(themeShellPath)
	userRaw, _ := os.ReadFile(userShellPath)

	pal := parsePalette(string(colorsRaw))
	shell := parseSimpleTOML(string(themeRaw))
	for k, v := range parseSimpleTOML(string(userRaw)) {
		shell[k] = v
	}

	style := Default()
	style.Text = RGBA{0, 0, 0, 255}.Packed()

	// Font: [font] base-size is the rem root, [font] body pins the body size.
	baseSize := leadingInt(shell["font.base-size"], 12)
	if baseSize < 1 {
		baseSize = 1
	}
	fontScale := math.Max(1.0/12.0, float64(baseSize)/12.0)
	fontSize := int(math.Floor(float64(baseSize) + 0.5))
	if v, ok := numeric(shell["font.body"]); ok && v > 0 {
		fontSize = int(math.Floor(v + 0.5))
	}
	if fontSize < 1 {
		fontSize = 1
	}

	barScaleWithFont := boolToken(shell["bar.scale-with-font"], true)
	barBase := 26.0
	if v, ok := numeric(shell["bar.size-horizontal"]); ok && v > 0 {
		barBase = v
	}
	if barScaleWithFont {
		barBase *= fontScale
	}
	barHeight := int(math.Max(1, math.Floor(barBase+0.5)))

	// Spacing scale drives the border width (Style.space(2)).
	spacingScale, ok := numeric(shell["spacing.scale"])
	if !ok || spacingScale < 0 {
		spacingScale = 1.0
	}
	spacingWithFont := boolToken(shell["spacing.scale-with-font"], true)
	effectiveSpacing := spacingScale
	if spacingWithFont {
		effectiveSpacing *= fontScale
	}
	borderWidth := int(math.Max(1, math.Floor(2*effectiveSpacing+0.5)))
	if v, ok := numeric(shell["popups.border-width"]); ok {
		borderWidth = int(math.Max(0, math.Floor(v+0.5)))
	}

	// Colors: popups.background / background-alpha, popups.border / border-alpha.
	res := resolver{shell: shell, pal: pal}
	background := res.composed("popups.background", "popups.background-alpha", pal.background)
	border := res.composed("popups.border", "popups.border-alpha", pal.accent)

	family := strings.TrimSpace(bar.FontFamily)
	if family == "" {
		family = "monospace"
	}
	if bar.FontSize > 0 {
		fontSize = bar.FontSize
	}
	if radius < 0 {
		radius = 0
	}

	style.FontFamily = family
	style.FontSize = fontSize
	style.BarHeight = barHeight
	style.Padding = 6
	style.ExtraWidth = 6
	style.Spacing = 8
	style.LabelGap = 3
	style.BorderWidth = borderWidth
	style.Radius = radius
	style.Background = background.Packed()
	style.Border = border.Packed()
	style.Text = RGBA{0, 0, 0, 255}.Packed()
	return style
}

// HyprlandRounding asks Hyprland for decoration:rounding, which is the shell's
// Style.cornerRadius. Returns 0 when Hyprland is not reachable.
func HyprlandRounding() int {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "hyprctl", "getoption", "decoration:rounding", "-j").Output()
	if err != nil {
		return 0
	}
	var doc struct {
		Int   *float64 `json:"int"`
		Float *float64 `json:"float"`
	}
	if json.Unmarshal(out, &doc) != nil {
		return 0
	}
	if doc.Int != nil && *doc.Int > 0 {
		return int(math.Floor(*doc.Int + 0.5))
	}
	if doc.Float != nil && *doc.Float > 0 {
		return int(math.Floor(*doc.Float + 0.5))
	}
	return 0
}

type palette struct {
	foreground RGBA
	background RGBA
	accent     RGBA
	urgent     RGBA
	warning    RGBA
	muted      RGBA
}

func defaultPalette() palette {
	return palette{
		foreground: RGBA{0xca, 0xcc, 0xcc, 0xff},
		background: RGBA{0x10, 0x13, 0x15, 0xff},
		accent:     RGBA{0xca, 0xcc, 0xcc, 0xff},
		urgent:     RGBA{0xa5, 0x55, 0x55, 0xff},
		warning:    RGBA{0xc4, 0xa3, 0x5a, 0xff},
		muted:      RGBA{0x70, 0x78, 0x80, 0xff},
	}
}

func parsePalette(raw string) palette {
	values := parseSimpleTOML(raw)
	p := defaultPalette()
	pick := func(keys ...string) (RGBA, bool) {
		for _, k := range keys {
			if v, ok := values[k]; ok {
				if c, ok := parseColorToken(v); ok {
					return c, true
				}
			}
		}
		return RGBA{}, false
	}
	if c, ok := pick("foreground", "color7"); ok {
		p.foreground = c
	}
	if c, ok := pick("background", "color0"); ok {
		p.background = c
	}
	if c, ok := pick("accent", "color4"); ok {
		p.accent = c
	}
	if c, ok := pick("red", "color1"); ok {
		p.urgent = c
	}
	if c, ok := pick("yellow", "color3"); ok {
		p.warning = c
	}
	if c, ok := pick("muted", "color8"); ok {
		p.muted = c
	}
	return p
}

type resolver struct {
	shell map[string]string
	pal   palette
}

func (r resolver) composed(key, alphaKey string, fallback RGBA) RGBA {
	token := strings.TrimSpace(r.shell[key])
	c, ok := r.resolve(token)
	if !ok {
		c = fallback
	}
	alpha := 1.0
	if v, ok := numeric(r.shell[alphaKey]); ok {
		alpha = clamp(v, 0, 1)
	}
	c.A = uint8(math.Round(float64(c.A) * alpha))
	return c
}

func (r resolver) lookupRole(role string) (string, bool) {
	if v, ok := r.shell[role]; ok {
		return v, true
	}
	// Be forgiving about key case in user-supplied shell.toml files.
	for k, v := range r.shell {
		if strings.EqualFold(k, role) {
			return v, true
		}
	}
	return "", false
}

func (r resolver) resolve(raw string) (RGBA, bool) {
	seen := map[string]bool{}
	token := firstToken(raw)
	for token != "" {
		role := strings.ToLower(token)
		if !seen[role] {
			if v, ok := r.lookupRole(role); ok {
				trimmed := strings.TrimSpace(v)
				if trimmed != "" && trimmed != token {
					seen[role] = true
					token = firstToken(v)
					continue
				}
			}
		}
		switch role {
		case "foreground", "text":
			return r.pal.foreground, true
		case "background":
			return r.pal.background, true
		case "accent":
			return r.pal.accent, true
		case "urgent":
			return r.pal.urgent, true
		case "warning":
			return r.pal.warning, true
		case "muted":
			return r.pal.muted, true
		case "transparent":
			return RGBA{}, true
		}
		return parseColorToken(token)
	}
	return RGBA{}, false
}

func firstToken(raw string) string {
	for _, f := range strings.Fields(raw) {
		if strings.HasSuffix(strings.ToLower(f), "deg") {
			continue
		}
		return f
	}
	return ""
}

func parseColorToken(token string) (RGBA, bool) {
	s := strings.TrimSpace(token)
	if s == "" {
		return RGBA{}, false
	}
	lower := strings.ToLower(s)
	switch lower {
	case "transparent":
		return RGBA{0, 0, 0, 0}, true
	case "black":
		return RGBA{0, 0, 0, 255}, true
	case "white":
		return RGBA{255, 255, 255, 255}, true
	case "red":
		return RGBA{255, 0, 0, 255}, true
	case "green":
		return RGBA{0, 128, 0, 255}, true
	case "blue":
		return RGBA{0, 0, 255, 255}, true
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		parse := func(part string) (uint8, bool) {
			if len(part) == 1 {
				part += part
			}
			v, err := strconv.ParseUint(part, 16, 8)
			if err != nil {
				return 0, false
			}
			return uint8(v), true
		}
		switch len(h) {
		case 3, 4:
			r, ok1 := parse(h[0:1])
			g, ok2 := parse(h[1:2])
			b, ok3 := parse(h[2:3])
			a := uint8(255)
			ok4 := true
			if len(h) == 4 {
				a, ok4 = parse(h[3:4])
			}
			if ok1 && ok2 && ok3 && ok4 {
				return RGBA{r, g, b, a}, true
			}
		case 6, 8:
			r, ok1 := parse(h[0:2])
			g, ok2 := parse(h[2:4])
			b, ok3 := parse(h[4:6])
			a := uint8(255)
			ok4 := true
			if len(h) == 8 {
				a, ok4 = parse(h[6:8])
			}
			if ok1 && ok2 && ok3 && ok4 {
				return RGBA{r, g, b, a}, true
			}
		}
		return RGBA{}, false
	}
	if strings.HasPrefix(lower, "rgb(") || strings.HasPrefix(lower, "rgba(") {
		open := strings.IndexByte(s, '(')
		closeIdx := strings.LastIndexByte(s, ')')
		if open < 0 || closeIdx < open {
			return RGBA{}, false
		}
		body := s[open+1 : closeIdx]
		body = strings.ReplaceAll(body, "/", ",")
		parts := strings.Split(body, ",")
		if len(parts) < 3 {
			return RGBA{}, false
		}
		channel := func(p string) (uint8, bool) {
			p = strings.TrimSpace(p)
			if strings.HasSuffix(p, "%") {
				v, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
				if err != nil {
					return 0, false
				}
				return uint8(math.Round(clamp(v, 0, 100) * 255 / 100)), true
			}
			v, err := strconv.ParseFloat(p, 64)
			if err != nil {
				return 0, false
			}
			return uint8(math.Round(clamp(v, 0, 255))), true
		}
		r, ok1 := channel(parts[0])
		g, ok2 := channel(parts[1])
		b, ok3 := channel(parts[2])
		a := uint8(255)
		ok4 := true
		if len(parts) >= 4 {
			p := strings.TrimSpace(parts[3])
			var v float64
			var err error
			if strings.HasSuffix(p, "%") {
				v, err = strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
				v /= 100
			} else {
				v, err = strconv.ParseFloat(p, 64)
			}
			if err != nil {
				ok4 = false
			} else {
				a = uint8(math.Round(clamp(v, 0, 1) * 255))
			}
		}
		if ok1 && ok2 && ok3 && ok4 {
			return RGBA{r, g, b, a}, true
		}
	}
	return RGBA{}, false
}

// parseSimpleTOML understands the subset of TOML used by colors.toml and
// shell.toml: [section] headers and key = value lines. Keys outside a section
// are stored bare; keys inside one are stored as "section.key".
func parseSimpleTOML(raw string) map[string]string {
	out := make(map[string]string)
	section := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if end := strings.IndexByte(line, ']'); end > 1 {
				section = strings.TrimSpace(line[1:end])
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := parseTOMLValue(strings.TrimSpace(line[eq+1:]))
		if key == "" {
			continue
		}
		if section != "" {
			out[section+"."+key] = value
		} else {
			out[key] = value
		}
	}
	return out
}

func parseTOMLValue(raw string) string {
	if raw == "" {
		return ""
	}
	if raw[0] == '"' || raw[0] == '\'' {
		quote := raw[0]
		if end := strings.IndexByte(raw[1:], quote); end >= 0 {
			return raw[1 : 1+end]
		}
		return raw[1:]
	}
	// Strip inline comment (but keep a leading #, which is a bare color).
	if idx := strings.Index(raw, " #"); idx >= 0 {
		raw = raw[:idx]
	}
	if idx := strings.Index(raw, "\t#"); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}

func numeric(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func leadingInt(raw string, fallback int) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == start {
		return fallback
	}
	v, err := strconv.Atoi(s[:i])
	if err != nil {
		return fallback
	}
	return v
}

func boolToken(raw string, fallback bool) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return fallback
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
