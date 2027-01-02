/*
 * x11_c.h - thin C wrapper around libxcb and xcb-imdkit.
 *
 * The wrapper implements the server side of the XIM protocol: it owns the
 * connection to the X server, the XIM server object and the keyboard state.
 * The Go code only deals with plain integers and strings.  The Go callbacks
 * are implemented in x11.go and exported with cgo.
 */
#ifndef OMARCHY_RIME_X11_C_H
#define OMARCHY_RIME_X11_C_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct omarchy_rime_x11 omarchy_rime_x11;

/* Connect to the X server and register the XIM server under `name`.
 * The name has to match the XMODIFIERS variable of the clients
 * (XMODIFIERS=@im=name). */
omarchy_rime_x11 *omarchy_x11_connect(const char *name);

/* Tear everything down. */
void omarchy_x11_disconnect(omarchy_rime_x11 *x11);

/* Wait for X events and dispatch them to the XIM protocol.
 * Returns 1 when events were dispatched, 0 on timeout and -1 on error. */
int omarchy_x11_poll(omarchy_rime_x11 *x11, int timeout_ms);

/* Forward the key event that is currently processed to the client. */
int omarchy_x11_forward_key(omarchy_rime_x11 *x11);

/* Commit UTF-8 text to the focused client. */
int omarchy_x11_commit(omarchy_rime_x11 *x11, const char *utf8);

/* Show the composing text in the focused client.  The caret is given in
 * characters, counted from the start of the preedit. */
int omarchy_x11_set_preedit(omarchy_rime_x11 *x11, const char *utf8, uint32_t caret);

/* Caret position of the focused input context in root coordinates.
 * Returns 1 when a position is available, 0 otherwise. */
int omarchy_x11_get_caret(const omarchy_rime_x11 *x11, int32_t *out_x,
                          int32_t *out_y, int32_t *out_w, int32_t *out_h);

/* Whether a client currently uses the input method. */
int omarchy_x11_is_active(const omarchy_rime_x11 *x11);

#ifdef __cplusplus
}
#endif

#endif /* OMARCHY_RIME_X11_C_H */
