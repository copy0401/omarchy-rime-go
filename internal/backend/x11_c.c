/*
 * x11_c.c - libxcb glue for the XIM server of the omarchy-rime input method.
 *
 * The XIM protocol is a synchronous request/reply protocol between an
 * application (the IM library) and the input method server.  The client
 * sends every key event with XIM_FORWARD_EVENT and the server either
 * commits text or sends the key event back so that the client can handle
 * it normally.
 *
 * The protocol itself is implemented by xcb-imdkit, this file only takes
 * care of the connection, the keyboard state and the preedit handling.
 */

#include "x11_c.h"

#include <errno.h>
#include <poll.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include <xcb/xcb.h>
#include <xcb/xcb_aux.h>
#include <xcb/xproto.h>

#include <xcb-imdkit/encoding.h>
#include <xcb-imdkit/imdkit.h>
#include <xcb-imdkit/ximproto.h>

#include <xkbcommon/xkbcommon.h>
#include <xkbcommon/xkbcommon-x11.h>

/* Implemented in Go (x11.go). */
extern void omarchyGoX11Key(uint32_t keysym, uint32_t mask, uint32_t keycode, int pressed);
extern void omarchyGoX11Focus(int focused);

/* The maximum number of XIM clients that are tracked at the same time. */
#define OMARCHY_X11_MAX_CLIENTS 16

static int x11_debug(void);

/* The index of the encodings in the list that is handed to xcb_im_create. */
#define OMARCHY_X11_ENCODING_COMPOUND_TEXT 0
#define OMARCHY_X11_ENCODING_UTF8_STRING 1

typedef struct {
    xcb_im_client_t *client;
    int use_utf8;
} omarchy_x11_client;

struct omarchy_rime_x11 {
    xcb_connection_t *conn;
    int screen;
    xcb_window_t window;
    xcb_im_t *im;

    struct xkb_context *xkb_ctx;
    struct xkb_keymap *keymap;
    struct xkb_state *state;

    omarchy_x11_client clients[OMARCHY_X11_MAX_CLIENTS];

    /* The input context that currently has the focus. */
    xcb_im_input_context_t *focus_ic;
    xcb_im_client_t *focus_client;

    /* The key event that is currently processed by the callback. */
    xcb_key_press_event_t *current_event;

    int preedit_started;
    uint32_t preedit_length;
    int active;

    /* Caret (spot location) of the focused input context in root
     * coordinates.  Used by the caret candidate window mode. */
    int caret_valid;
    int32_t caret_x;
    int32_t caret_y;
    int32_t caret_w;
    int32_t caret_h;
    xcb_window_t caret_win;
    int32_t caret_spot_x;
    int32_t caret_spot_y;
};

/* ------------------------------------------------------------------ */
/* Keyboard state                                                     */
/* ------------------------------------------------------------------ */

/* The modifier mask that librime expects.  Only the modifiers that have a
 * meaning for the key bindings are reported, the X11 modifiers that only
 * change the keyboard layout (Mod2 for example) would break the matching
 * of the key bindings. */
#define OMARCHY_X11_MASK_SHIFT   (1u << 0)
#define OMARCHY_X11_MASK_LOCK    (1u << 1)
#define OMARCHY_X11_MASK_CONTROL (1u << 2)
#define OMARCHY_X11_MASK_MOD1    (1u << 3)
#define OMARCHY_X11_MASK_MOD4    (1u << 6)

static uint32_t rime_mask(struct xkb_state *state) {
    uint32_t mask = 0;
    const uint32_t pressed = XKB_STATE_MODS_DEPRESSED | XKB_STATE_MODS_LATCHED;

    if (xkb_state_mod_name_is_active(state, XKB_MOD_NAME_SHIFT, pressed) > 0)
        mask |= OMARCHY_X11_MASK_SHIFT;
    if (xkb_state_mod_name_is_active(state, XKB_MOD_NAME_CAPS, XKB_STATE_MODS_LOCKED) > 0)
        mask |= OMARCHY_X11_MASK_LOCK;
    if (xkb_state_mod_name_is_active(state, XKB_MOD_NAME_CTRL, pressed) > 0)
        mask |= OMARCHY_X11_MASK_CONTROL;
    if (xkb_state_mod_name_is_active(state, XKB_MOD_NAME_ALT, pressed) > 0)
        mask |= OMARCHY_X11_MASK_MOD1;
    if (xkb_state_mod_name_is_active(state, XKB_MOD_NAME_LOGO, pressed) > 0)
        mask |= OMARCHY_X11_MASK_MOD4;

    return mask;
}

/* Load the keyboard map of the X server and create the matching state. */
static int refresh_keymap(omarchy_rime_x11 *self) {
    int32_t device_id = xkb_x11_get_core_keyboard_device_id(self->conn);
    if (device_id < 0)
        return -1;

    struct xkb_keymap *keymap = xkb_x11_keymap_new_from_device(
        self->xkb_ctx, self->conn, device_id, XKB_KEYMAP_COMPILE_NO_FLAGS);
    if (!keymap)
        return -1;

    struct xkb_state *state =
        xkb_x11_state_new_from_device(keymap, self->conn, device_id);
    if (!state) {
        xkb_keymap_unref(keymap);
        return -1;
    }

    if (self->state)
        xkb_state_unref(self->state);
    if (self->keymap)
        xkb_keymap_unref(self->keymap);

    self->keymap = keymap;
    self->state = state;
    return 0;
}

/* ------------------------------------------------------------------ */
/* Clients                                                            */
/* ------------------------------------------------------------------ */
/* Look up the client entry, creating it when it is seen the first time. */
static omarchy_x11_client *client_entry(omarchy_rime_x11 *self,
                                         xcb_im_client_t *client) {
    for (int i = 0; i < OMARCHY_X11_MAX_CLIENTS; i++) {
        if (self->clients[i].client == client)
            return &self->clients[i];
    }

    for (int i = 0; i < OMARCHY_X11_MAX_CLIENTS; i++) {
        if (!self->clients[i].client) {
            self->clients[i].client = client;
            self->clients[i].use_utf8 = 0;
            return &self->clients[i];
        }
    }

    return NULL;
}

/* Whether the client negotiated the UTF-8 encoding. */
static int client_use_utf8(omarchy_rime_x11 *self, xcb_im_client_t *client) {
    omarchy_x11_client *entry = client_entry(self, client);
    return entry ? entry->use_utf8 : 0;
}

/* Refresh the caret position of the focused input context from the XIM
 * preedit attributes.  Clients report XNSpotLocation relative to their client
 * window, so it is translated to root coordinates here.  GTK repeats
 * XIM_SET_IC_VALUES with the same spot on every redraw, so an unchanged
 * spot/window is skipped. */
static void update_caret(omarchy_rime_x11 *self) {
    if (!self || !self->conn || !self->focus_ic) {
        if (self)
            self->caret_valid = 0;
        return;
    }

    const xcb_im_preedit_attr_t *attr =
        xcb_im_input_context_get_preedit_attr(self->focus_ic);
    uint32_t mask = xcb_im_input_context_get_preedit_attr_mask(self->focus_ic);
    if (!attr || !(mask & XCB_XIM_XNSpotLocation_MASK)) {
        self->caret_valid = 0;
        return;
    }

    xcb_window_t win = xcb_im_input_context_get_client_window(self->focus_ic);
    if (!win)
        win = xcb_im_input_context_get_focus_window(self->focus_ic);

    int32_t spot_x = attr->spot_location.x;
    int32_t spot_y = attr->spot_location.y;
    int32_t height = 24;
    if ((mask & XCB_XIM_XNArea_MASK) && attr->area.height > 0)
        height = attr->area.height;

    if (self->caret_valid && self->caret_win == win &&
        self->caret_spot_x == spot_x && self->caret_spot_y == spot_y)
        return;

    xcb_screen_t *screen = xcb_aux_get_screen(self->conn, self->screen);
    if (!screen)
        return;

    int32_t root_x = spot_x;
    int32_t root_y = spot_y;
    if (win) {
        xcb_translate_coordinates_reply_t *reply = xcb_translate_coordinates_reply(
            self->conn,
            xcb_translate_coordinates(self->conn, win, screen->root, spot_x, spot_y),
            NULL);
        if (!reply)
            return;
        root_x = reply->dst_x;
        root_y = reply->dst_y;
        free(reply);
    }

    if (x11_debug())
        fprintf(stderr, "[xim] caret spot=%d,%d win=%u mask=0x%x -> root=%d,%d h=%d\n",
                spot_x, spot_y, (unsigned)win, mask, root_x, root_y, height);

    self->caret_x = root_x;
    self->caret_y = root_y;
    self->caret_w = 1;
    self->caret_h = height > 0 ? height : 24;
    self->caret_win = win;
    self->caret_spot_x = spot_x;
    self->caret_spot_y = spot_y;
    self->caret_valid = 1;
}

/* ------------------------------------------------------------------ */
/* The XIM callback                                                   */
/* ------------------------------------------------------------------ */

static void x11_callback(xcb_im_t *im, xcb_im_client_t *client,
                         xcb_im_input_context_t *ic,
                         const xcb_im_packet_header_fr_t *hdr, void *frame,
                         void *arg, void *user_data) {
    omarchy_rime_x11 *self = (omarchy_rime_x11 *)user_data;

    switch (hdr->major_opcode) {
    case XCB_XIM_ENCODING_NEGOTIATION: {
        /* The argument is the index of the encoding in our own list. */
        if (arg) {
            uint16_t index = *(uint16_t *)arg;
            omarchy_x11_client *entry = client_entry(self, client);
            if (entry)
                entry->use_utf8 = (index == OMARCHY_X11_ENCODING_UTF8_STRING);
        }
        return;
    }

    case XCB_XIM_DISCONNECT: {
        omarchy_x11_client *entry = client_entry(self, client);
        if (entry)
            entry->client = NULL;
        if (self->focus_client == client) {
            self->focus_client = NULL;
            self->focus_ic = NULL;
            self->active = 0;
            self->caret_valid = 0;
            omarchyGoX11Focus(0);
        }
        return;
    }

    case XCB_XIM_SET_IC_VALUES: {
        if (self->focus_ic == ic)
            update_caret(self);
        return;
    }

    case XCB_XIM_SET_IC_FOCUS: {
        self->focus_ic = ic;
        self->focus_client = client;
        self->active = 1;
        update_caret(self);
        omarchyGoX11Focus(1);
        return;
    }

    case XCB_XIM_UNSET_IC_FOCUS: {
        if (self->focus_ic == ic) {
            self->focus_ic = NULL;
            self->focus_client = NULL;
            self->active = 0;
            self->caret_valid = 0;
            omarchyGoX11Focus(0);
        }
        return;
    }

    case XCB_XIM_DESTROY_IC: {
        if (self->focus_ic == ic) {
            self->focus_ic = NULL;
            self->focus_client = NULL;
            self->active = 0;
            self->caret_valid = 0;
            omarchyGoX11Focus(0);
        }
        return;
    }

    case XCB_XIM_RESET_IC: {
        /* The client starts a new composition, drop the preedit. */
        self->preedit_started = 0;
        self->preedit_length = 0;
        update_caret(self);
        return;
    }

    case XCB_XIM_FORWARD_EVENT: {
        xcb_key_press_event_t *event = (xcb_key_press_event_t *)arg;
        if (!event || !self->state)
            return;

        const int pressed = (event->response_type & ~0x80) == XCB_KEY_PRESS;
        const uint32_t keycode = event->detail;

        /* The X11 modifier bits have the same position as the XKB ones,
         * except for the lock bit which is a locked modifier. */
        const uint32_t depressed = event->state & ~(1u << 1) & 0xffu;
        const uint32_t locked = event->state & (1u << 1);
        xkb_state_update_mask(self->state, depressed, 0, locked, 0, 0, 0);

        const uint32_t sym = xkb_state_key_get_one_sym(self->state, keycode);
        const uint32_t mask = rime_mask(self->state);

        self->focus_ic = ic;
        self->focus_client = client;
        self->current_event = event;
        update_caret(self);

        omarchyGoX11Key(sym, mask, keycode, pressed);

        self->current_event = NULL;
        return;
    }

    default:
        return;
    }
}

/* ------------------------------------------------------------------ */
/* Connection and event loop                                          */
/* ------------------------------------------------------------------ */

/* Whether the debug output of the XIM library is wanted. */
static int x11_debug(void) {
    static int value = -1;
    if (value < 0) {
        const char *env = getenv("OMARCHY_RIME_DEBUG");
        value = (env && *env && *env != '0') ? 1 : 0;
    }
    return value;
}

/* Forward the log messages of the XIM library. */
static void x11_logger(const char *format, ...) {
    if (!x11_debug())
        return;

    va_list args;
    va_start(args, format);
    fprintf(stderr, "[xim] ");
    vfprintf(stderr, format, args);
    va_end(args);
}

/* Handle a single X event. */
static void handle_event(omarchy_rime_x11 *self, xcb_generic_event_t *event) {
    const uint8_t response = event->response_type & ~0x80;

    if (response == XCB_MAPPING_NOTIFY) {
        xcb_mapping_notify_event_t *mapping = (xcb_mapping_notify_event_t *)event;
        if (mapping->request == XCB_MAPPING_KEYBOARD ||
            mapping->request == XCB_MAPPING_MODIFIER) {
            refresh_keymap(self);
        }
        return;
    }

    xcb_im_filter_event(self->im, event);
}

omarchy_rime_x11 *omarchy_x11_connect(const char *name) {
    if (!name || !*name)
        return NULL;

    omarchy_rime_x11 *self = calloc(1, sizeof(*self));
    if (!self)
        return NULL;

    int screen = 0;
    self->conn = xcb_connect(NULL, &screen);
    if (!self->conn || xcb_connection_has_error(self->conn)) {
        if (self->conn)
            xcb_disconnect(self->conn);
        free(self);
        return NULL;
    }
    self->screen = screen;

    xcb_screen_t *xcb_screen = xcb_aux_get_screen(self->conn, screen);
    if (!xcb_screen) {
        xcb_disconnect(self->conn);
        free(self);
        return NULL;
    }

    /* The server window is only a placeholder that owns the XIM server
     * name, it is never mapped. */
    self->window = xcb_generate_id(self->conn);
    xcb_create_window(self->conn, XCB_COPY_FROM_PARENT, self->window,
                      xcb_screen->root, 0, 0, 1, 1, 1,
                      XCB_WINDOW_CLASS_INPUT_OUTPUT, xcb_screen->root_visual,
                      0, NULL);

    /* The preedit callbacks are the style that the GTK input method
     * module uses, the over the spot preedit is the fallback for the
     * clients that draw the preedit themselves. */
    static uint32_t styles[] = {
        XCB_IM_PreeditCallbacks | XCB_IM_StatusCallbacks,
        XCB_IM_PreeditCallbacks | XCB_IM_StatusNothing,
        XCB_IM_PreeditPosition | XCB_IM_StatusNothing,
        XCB_IM_PreeditNothing | XCB_IM_StatusNothing,
    };
    static char *encodings[] = {
        "COMPOUND_TEXT",
        "UTF8_STRING",
    };

    xcb_im_styles_t input_styles = {
        .nStyles = sizeof(styles) / sizeof(styles[0]),
        .styles = styles,
    };
    xcb_im_encodings_t encoding_list = {
        .nEncodings = sizeof(encodings) / sizeof(encodings[0]),
        .encodings = encodings,
    };

    self->im = xcb_im_create(self->conn, screen, self->window, name,
                             XCB_IM_ALL_LOCALES, &input_styles, NULL, NULL,
                             &encoding_list, 0, x11_callback, self);
    if (!self->im) {
        xcb_disconnect(self->conn);
        free(self);
        return NULL;
    }

    xcb_im_set_log_handler(self->im, x11_logger);

    if (!xcb_im_open_im(self->im)) {
        /* Another input method already owns the server name. */
        xcb_im_destroy(self->im);
        xcb_disconnect(self->conn);
        free(self);
        return NULL;
    }

    /* The keyboard state is needed to translate the key events. */
    self->xkb_ctx = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    if (!self->xkb_ctx)
        goto fail;

    /* The XKB extension has to be selected before the keymap is read. */
    uint16_t major = 0, minor = 0;
    if (!xkb_x11_setup_xkb_extension(self->conn, 1, 0,
                                     XKB_X11_SETUP_XKB_EXTENSION_NO_FLAGS,
                                     &major, &minor, NULL, NULL))
        goto fail;

    if (refresh_keymap(self) < 0)
        goto fail;

    /* The compound text conversion needs the Xlib locale tables. */
    xcb_compound_text_init();
    xcb_flush(self->conn);

    return self;

fail:
    omarchy_x11_disconnect(self);
    return NULL;
}

void omarchy_x11_disconnect(omarchy_rime_x11 *self) {
    if (!self)
        return;

    if (self->im) {
        xcb_im_close_im(self->im);
        xcb_im_destroy(self->im);
        self->im = NULL;
    }

    if (self->state) {
        xkb_state_unref(self->state);
        self->state = NULL;
    }
    if (self->keymap) {
        xkb_keymap_unref(self->keymap);
        self->keymap = NULL;
    }
    if (self->xkb_ctx) {
        xkb_context_unref(self->xkb_ctx);
        self->xkb_ctx = NULL;
    }

    if (self->conn) {
        xcb_disconnect(self->conn);
        self->conn = NULL;
    }

    free(self);
}

int omarchy_x11_poll(omarchy_rime_x11 *self, int timeout_ms) {
    if (!self || !self->conn)
        return -1;

    int handled = 0;
    xcb_generic_event_t *event;

    /* Dispatch the events that are already queued. */
    while ((event = xcb_poll_for_event(self->conn))) {
        handle_event(self, event);
        free(event);
        handled = 1;
    }

    if (handled)
        return 1;

    struct pollfd pfd;
    pfd.fd = xcb_get_file_descriptor(self->conn);
    pfd.events = POLLIN;
    pfd.revents = 0;

    int rc = poll(&pfd, 1, timeout_ms);
    if (rc < 0)
        return (errno == EINTR) ? 0 : -1;
    if (rc == 0)
        return 0;

    while ((event = xcb_poll_for_event(self->conn))) {
        handle_event(self, event);
        free(event);
        handled = 1;
    }

    return handled ? 1 : 0;
}

/* ------------------------------------------------------------------ */
/* Talking to the client                                              */
/* ------------------------------------------------------------------ */

int omarchy_x11_forward_key(omarchy_rime_x11 *self) {
    if (!self || !self->im || !self->focus_ic || !self->current_event)
        return -1;

    xcb_im_forward_event(self->im, self->focus_ic, self->current_event);
    return 0;
}

/* Convert UTF-8 into the encoding the client negotiated.  The result has
 * to be freed with free(). */
static char *encode_text(omarchy_rime_x11 *self, const char *utf8,
                         uint32_t *out_length) {
    if (client_use_utf8(self, self->focus_client)) {
        size_t length = strlen(utf8);
        char *copy = malloc(length + 1);
        if (!copy)
            return NULL;
        memcpy(copy, utf8, length + 1);
        *out_length = (uint32_t)length;
        return copy;
    }

    size_t length = 0;
    char *text = xcb_utf8_to_compound_text(utf8, strlen(utf8), &length);
    if (!text)
        return NULL;

    *out_length = (uint32_t)length;
    return text;
}

int omarchy_x11_commit(omarchy_rime_x11 *self, const char *utf8) {
    if (!self || !self->im || !self->focus_ic || !utf8)
        return -1;

    if (x11_debug())
        fprintf(stderr, "[xim] commit \"%s\"\n", utf8);

    uint32_t length = 0;
    char *text = encode_text(self, utf8, &length);
    if (!text)
        return -1;

    xcb_im_commit_string(self->im, self->focus_ic, XCB_XIM_LOOKUP_CHARS, text,
                         length, 0);
    free(text);
    return 0;
}

/* Count the characters of a UTF-8 string. */
static uint32_t utf8_length(const char *text) {
    uint32_t length = 0;
    for (const unsigned char *p = (const unsigned char *)text; *p; p++) {
        if ((*p & 0xc0) != 0x80)
            length++;
    }
    return length;
}

int omarchy_x11_set_preedit(omarchy_rime_x11 *self, const char *utf8,
                            uint32_t caret) {
    if (!self || !self->im || !self->focus_ic || !utf8)
        return -1;

    if (x11_debug())
        fprintf(stderr, "[xim] preedit \"%s\" caret=%u started=%d\n", utf8, caret,
                self->preedit_started);

    if (!utf8[0]) {
        /* Remove the preedit from the client. */
        if (self->preedit_started) {
            xcb_im_preedit_draw_fr_t frame;
            memset(&frame, 0, sizeof(frame));
            frame.caret = 0;
            frame.chg_first = 0;
            frame.chg_length = self->preedit_length;
            /* No string and no feedback. */
            frame.status = 1 | 2;
            frame.length_of_preedit_string = 0;
            frame.preedit_string = NULL;
            frame.feedback_array.size = 0;
            frame.feedback_array.items = NULL;

            xcb_im_preedit_draw_callback(self->im, self->focus_ic, &frame);
            xcb_im_preedit_done_callback(self->im, self->focus_ic);

            self->preedit_started = 0;
            self->preedit_length = 0;
        }
        return 0;
    }

    if (!self->preedit_started) {
        xcb_im_preedit_start_callback(self->im, self->focus_ic);
        self->preedit_started = 1;
        self->preedit_length = 0;
    }

    uint32_t length = 0;
    char *text = encode_text(self, utf8, &length);
    if (!text)
        return -1;

    /* The clients read one feedback value for every character of the
     * preedit.  A client that gets an empty feedback array (the "no
     * feedback" status bit) crashes, so the array is always filled. */
    const uint32_t characters = utf8_length(utf8);
    uint32_t *feedback = calloc(characters ? characters : 1, sizeof(uint32_t));
    if (!feedback) {
        free(text);
        return -1;
    }

    for (uint32_t i = 0; i < characters; i++)
        feedback[i] = XCB_XIM_UNDERLINE;

    xcb_im_preedit_draw_fr_t frame;
    memset(&frame, 0, sizeof(frame));
    frame.caret = caret;
    frame.chg_first = 0;
    frame.chg_length = self->preedit_length;
    frame.status = 0;
    frame.length_of_preedit_string = (uint16_t)length;
    frame.preedit_string = (uint8_t *)text;
    frame.feedback_array.size = characters;
    frame.feedback_array.items = feedback;

    xcb_im_preedit_draw_callback(self->im, self->focus_ic, &frame);
    free(feedback);
    free(text);

    self->preedit_length = characters;
    return 0;
}

int omarchy_x11_get_caret(const omarchy_rime_x11 *self, int32_t *out_x,
                          int32_t *out_y, int32_t *out_w, int32_t *out_h) {
    if (!self || !self->caret_valid)
        return 0;
    if (out_x) *out_x = self->caret_x;
    if (out_y) *out_y = self->caret_y;
    if (out_w) *out_w = self->caret_w;
    if (out_h) *out_h = self->caret_h;
    return 1;
}

int omarchy_x11_is_active(const omarchy_rime_x11 *self) {
    return self ? self->active : 0;
}
