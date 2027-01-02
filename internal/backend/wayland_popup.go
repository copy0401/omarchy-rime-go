package backend

/*
#cgo pkg-config: wayland-client wayland-cursor xkbcommon cairo pangocairo
#cgo CFLAGS: -I${SRCDIR}
#include <stdlib.h>
#include "wayland_c.h"
*/
import "C"

import (
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unsafe"

	"github.com/omarchy/omarchy-rime-go/internal/barcfg"
	"github.com/omarchy/omarchy-rime-go/internal/popupstyle"
)

type popupRuntime struct {
	mode       string
	style      popupstyle.Style
	loaded     bool
	stamp      string
	lastRadius int
	lastRound  time.Time
}

// watchPaths returns the files whose changes affect the popup style.
func popupWatchPaths() []string {
	home, _ := os.UserHomeDir()
	theme := filepath.Join(home, ".local", "state", "omarchy", "current", "theme")
	return []string{
		barcfg.Path(),
		filepath.Join(theme, "colors.toml"),
		filepath.Join(theme, "shell.toml"),
		filepath.Join(home, ".config", "omarchy", "shell.toml"),
	}
}

func fileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "-"
	}
	return strconv.FormatInt(info.ModTime().UnixNano(), 10) + ":" + strconv.FormatInt(info.Size(), 10)
}

func popupStamp() string {
	var out string
	for _, path := range popupWatchPaths() {
		out += path + "=" + fileStamp(path) + ";"
	}
	return out
}

// refreshPopupConfig reloads bar.json and the Omarchy theme when any watched
// file changed.  It runs on the Wayland event loop goroutine.
func (b *WaylandBackend) refreshPopupConfig() {
	stamp := popupStamp()
	now := time.Now()
	needRounding := b.popup.lastRound.IsZero() || now.Sub(b.popup.lastRound) >= 5*time.Second
	if b.popup.loaded && stamp == b.popup.stamp && !needRounding {
		return
	}
	radius := b.popup.lastRadius
	if !b.popup.loaded || stamp != b.popup.stamp || needRounding {
		radius = popupstyle.HyprlandRounding()
		b.popup.lastRound = now
	}
	if b.popup.loaded && stamp == b.popup.stamp && radius == b.popup.lastRadius {
		return
	}
	bar := barcfg.Load(barcfg.Path())
	style := popupstyle.Load(bar, radius)
	b.popup.mode = bar.CandidateWindow
	b.popup.style = style
	b.popup.loaded = true
	b.popup.stamp = stamp
	b.popup.lastRadius = radius
	debugLog("popup config mode=%s style=%+v", b.popup.mode, style)
}

func appendNulStrings(dst []byte, items []string) []byte {
	for _, item := range items {
		dst = append(dst, item...)
		dst = append(dst, 0)
	}
	return dst
}

// updateNativePopup pushes one candidate page to the C popup renderer.
// count == 0 hides the card.
func (b *WaylandBackend) updateNativePopup(style popupstyle.Style, candidates, labels []string, highlight, page, totalPages int, showPage bool) {
	if b.im == nil {
		return
	}
	count := len(candidates)
	family := C.CString(style.FontFamily)
	defer C.free(unsafe.Pointer(family))

	var candPtr, labelPtr unsafe.Pointer
	var candLen, labelLen C.size_t
	if count > 0 {
		candBuf := appendNulStrings(nil, candidates)
		labelBuf := appendNulStrings(nil, labels)
		candPtr = C.CBytes(candBuf)
		labelPtr = C.CBytes(labelBuf)
		defer C.free(candPtr)
		defer C.free(labelPtr)
		candLen = C.size_t(len(candBuf))
		labelLen = C.size_t(len(labelBuf))
	}
	show := C.int32_t(0)
	if showPage {
		show = 1
	}
	C.omarchy_im_popup_update(
		b.im,
		family,
		C.int32_t(style.FontSize),
		C.int32_t(style.BarHeight),
		C.int32_t(style.Padding),
		C.int32_t(style.ExtraWidth),
		C.int32_t(style.Spacing),
		C.int32_t(style.LabelGap),
		C.int32_t(style.BorderWidth),
		C.int32_t(style.Radius),
		C.uint32_t(style.Background),
		C.uint32_t(style.Border),
		C.uint32_t(style.Text),
		(*C.char)(candPtr), candLen,
		(*C.char)(labelPtr), labelLen,
		C.int32_t(count),
		C.int32_t(highlight),
		C.int32_t(page),
		C.int32_t(totalPages),
		show,
	)
}

// syncPopupFromEngine refreshes the native caret candidate card from the
// engine's current context.  It runs on the event loop goroutine after the C
// side reset its connection state, so the card is resent even when the
// context did not change.
func (b *WaylandBackend) syncPopupFromEngine() {
	if !b.popup.loaded {
		return
	}
	style := b.popup.style
	active := false
	b.mu.Lock()
	active = b.active
	b.mu.Unlock()

	if b.popup.mode != barcfg.ModeCaret || !active {
		b.updateNativePopup(style, nil, nil, 0, 0, 0, false)
		return
	}

	ctx, err := b.engine.GetContext()
	if err != nil || ctx == nil || len(ctx.Menu.Candidates) == 0 {
		b.updateNativePopup(style, nil, nil, 0, 0, 0, false)
		return
	}

	menu := ctx.Menu
	candidates := make([]string, len(menu.Candidates))
	for i, c := range menu.Candidates {
		candidates[i] = c.Text
	}
	labels, err := b.engine.SelectLabels()
	if err != nil {
		labels = nil
	}
	count := len(candidates)
	if len(labels) < count {
		padded := make([]string, count)
		copy(padded, labels)
		labels = padded
	} else if len(labels) > count {
		labels = labels[:count]
	}

	highlight := menu.Highlighted
	if highlight < 0 || highlight >= count {
		highlight = 0
	}
	page := menu.PageNo + 1
	if page < 1 {
		page = 1
	}
	totalPages := 0
	if menu.PageSize > 0 && menu.TotalCandidates > 0 {
		totalPages = (menu.TotalCandidates + menu.PageSize - 1) / menu.PageSize
	}
	showPage := totalPages > 1
	b.updateNativePopup(style, candidates, labels, highlight, page, totalPages, showPage)
}

// handlePopupSelect is called from the C pointer handler when the native
// candidate card is clicked.  It runs on the event loop goroutine.
func (b *WaylandBackend) handlePopupSelect(index int) {
	if b.engine == nil {
		return
	}
	commit, err := b.engine.SelectCandidate(index)
	if err != nil {
		return
	}
	if commit != "" {
		b.CommitText(commit)
	}
}

// handlePopupPage is called from the C wheel handler.  back == true moves to
// the previous page (wheel down), false to the next page (wheel up).
func (b *WaylandBackend) handlePopupPage(back bool) {
	if b.engine == nil {
		return
	}
	_ = b.engine.ChangePage(back)
}
