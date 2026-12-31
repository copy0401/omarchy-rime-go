/*
 * wayland_c.h - thin C wrapper around the Wayland input-method-v2 protocol.
 *
 * The wrapper keeps all libwayland details (protocol objects, xkb keymap,
 * listener callbacks) on the C side so that the Go code only deals with
 * plain integers and strings.  The Go callbacks are implemented in
 * wayland.go and exported with cgo.
 */
#ifndef OMARCHY_RIME_WAYLAND_C_H
#define OMARCHY_RIME_WAYLAND_C_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct omarchy_rime_im omarchy_rime_im;

/* Modifier masks, matching the X11 bits librime expects. */
#define OMARCHY_MASK_SHIFT   (1u << 0)
#define OMARCHY_MASK_LOCK    (1u << 1)
#define OMARCHY_MASK_CONTROL (1u << 2)
#define OMARCHY_MASK_MOD1    (1u << 3)
#define OMARCHY_MASK_MOD4    (1u << 6)

/* Connect to the Wayland display and bind the input method globals. */
omarchy_rime_im *omarchy_im_connect(void);

/* Tear everything down. */
void omarchy_im_disconnect(omarchy_rime_im *im);

/* Wait for the compositor and dispatch the incoming events.
 * Returns 1 when events were dispatched, 0 on timeout and -1 on error. */
int omarchy_im_poll(omarchy_rime_im *im, int timeout_ms);

/* Dispatch the events that are already queued. */
int omarchy_im_dispatch_pending(omarchy_rime_im *im);

/* Flush pending requests to the compositor. */
int omarchy_im_flush(omarchy_rime_im *im);

/* Arm or disarm the key repeat of a held key: the engine consumed the press
 * (1) and the key must repeat while it is held, or it was forwarded (0) and
 * the client does the repeating.  Call from the event loop thread (the key
 * handler). */
void omarchy_im_set_repeat_consumed(omarchy_rime_im *im, uint32_t key, int consumed);

/* Stop the in-flight synthetic repeat of the key being held.  Call when a
 * composition is committed or cleared so the timer does not keep firing the
 * held key (e.g. Backspace) into freshly committed text. */
void omarchy_im_disarm_repeat(omarchy_rime_im *im);

/* Whether a text input currently requested the input method. */
int omarchy_im_is_active(const omarchy_rime_im *im);

/* Number of `done` events received so far (the commit serial). */
uint32_t omarchy_im_serial(const omarchy_rime_im *im);

/* Whether a keymap has been received from the compositor. */
int omarchy_im_has_keymap(const omarchy_rime_im *im);

/* Translate a Wayland keycode into an X11 keysym plus modifier mask.
 * Returns 0 when no keymap is available yet. */
uint32_t omarchy_im_keysym(const omarchy_rime_im *im, uint32_t keycode, uint32_t *out_mask);

/* Send text to the focused client. */
void omarchy_im_commit_text(omarchy_rime_im *im, const char *utf8);

/* Show the composing text in the focused client. */
void omarchy_im_set_preedit(omarchy_rime_im *im, const char *utf8, int32_t cursor_begin, int32_t cursor_end);

/* Delete text around the cursor of the focused client. */
void omarchy_im_delete_surrounding(omarchy_rime_im *im, uint32_t before_length, uint32_t after_length);

/* Forward a key event the input method did not consume to the client. */
void omarchy_im_forward_key(omarchy_rime_im *im, uint32_t time, uint32_t keycode, uint32_t state);

/* Get the current text input rectangle (caret position) from the popup surface.
 * Returns 1 if a rectangle is available, 0 otherwise.  The values are in
 * surface-local coordinates. */
int omarchy_im_get_caret(const omarchy_rime_im *im, int32_t *out_x, int32_t *out_y, int32_t *out_w, int32_t *out_h);

#ifdef __cplusplus
}
#endif

#endif /* OMARCHY_RIME_WAYLAND_C_H */
