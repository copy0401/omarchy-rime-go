/*
 * wayland_c.c - libwayland glue for the omarchy-rime input method.
 *
 * Implements the compositor side of the input-method-v2 protocol:
 *
 *   zwp_input_method_manager_v2   -> zwp_input_method_v2
 *   zwp_input_method_v2.grab_keyboard -> zwp_input_method_keyboard_grab_v2
 *   zwp_virtual_keyboard_manager_v1 -> zwp_virtual_keyboard_v1
 *
 * Keys that the input method does not consume are replayed to the focused
 * client through the virtual keyboard, which is the mechanism the protocol
 * defines for input-method-v2 implementations.
 */

#include "wayland_c.h"

#include <errno.h>
#include <poll.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

#include <wayland-client.h>
#include <xkbcommon/xkbcommon.h>

#include "input-method-unstable-v2-client-header.h"
#include "virtual-keyboard-unstable-v1-client-header.h"

/* Implemented in Go (wayland.go). */
extern void omarchyGoActivate(void);
extern void omarchyGoDeactivate(void);
extern void omarchyGoDone(void);
extern void omarchyGoUnavailable(void);
extern void omarchyGoKey(uint32_t serial, uint32_t time, uint32_t key, uint32_t state);
extern void omarchyGoModifiers(uint32_t depressed, uint32_t latched, uint32_t locked, uint32_t group);
extern void omarchyGoError(const char *message);
extern void omarchyGoSurroundingText(const char *text, uint32_t cursor, uint32_t anchor);
extern void omarchyGoContentType(uint32_t hint, uint32_t purpose);
extern void omarchyGoTextChangeCause(uint32_t cause);

struct omarchy_rime_im {
    struct wl_display *display;
    struct wl_registry *registry;
    struct wl_seat *seat;
    struct zwp_input_method_manager_v2 *im_manager;
    struct zwp_input_method_v2 *input_method;
    struct zwp_virtual_keyboard_manager_v1 *vk_manager;
    struct zwp_virtual_keyboard_v1 *virtual_keyboard;
    struct zwp_input_method_keyboard_grab_v2 *keyboard_grab;
    struct wl_compositor *compositor;

    struct xkb_context *xkb_ctx;
    struct xkb_keymap *keymap;
    struct xkb_state *xkb_state;

    /* Keymap fd handed to the virtual keyboard. Kept open until it is
     * replaced so that the SCM_RIGHTS transfer cannot race with close(). */
    int keymap_fd;

    uint32_t serial;
    uint32_t mods_depressed;
    uint32_t mods_latched;
    uint32_t mods_locked;
    uint32_t group;

    uint32_t vk_depressed;
    uint32_t vk_latched;
    uint32_t vk_locked;
    uint32_t vk_group;
    int vk_mods_valid;

    /* Keys currently held down on the virtual keyboard.  The compositor
     * keeps the virtual keyboard's state independently of the physical one,
     * so a keyboard grab must not be released while one of these keys (or a
     * modifier) is still down.  Linux input keycodes fit in 10 bits. */
    uint32_t forwarded_down[1024 / 32];

    /* The virtual keyboard keymap is received asynchronously via grab_keymap.
     * We must not forward modifier events until the keymap is installed,
     * otherwise the compositor will error: "Mods event received before a keymap was set". */
    int vk_has_keymap;

    int active;
    int available;
    int have_keymap;

    /* input-method-v2 context state.  surrounding_text, text_change_cause
     * and content_type are double-buffered by the protocol: the events fill
     * the pending fields and the next done event applies them.  The string
     * is copied because the event buffer only lives for the callback. */
    char *surrounding_text;
    uint32_t surrounding_cursor;
    uint32_t surrounding_anchor;
    int has_surrounding;
    char *pending_surrounding_text;
    uint32_t pending_surrounding_cursor;
    uint32_t pending_surrounding_anchor;
    int surrounding_pending;

    uint32_t content_hint;
    uint32_t content_purpose;
    uint32_t pending_content_hint;
    uint32_t pending_content_purpose;
    int content_type_pending;

    uint32_t change_cause;
    uint32_t pending_change_cause;

    /* Key repeat: input-method-v2 does not repeat keys itself, the grab is
     * told the rate and the delay and the input method does the repeating
     * (the way fcitx5 does it).  Only keys the engine consumed repeat, so
     * omarchy_im_set_repeat_consumed() arms the timer from the Go side. */
    int32_t repeat_rate;      /* characters per second, <= 0 disables */
    int32_t repeat_delay;     /* milliseconds before the first repeat */
    uint32_t repeat_key;      /* Wayland keycode of the key being held */
    uint32_t repeat_serial;   /* serial of the key press */
    int repeat_armed;         /* the press was consumed by the engine */
    int64_t repeat_deadline;  /* monotonic ms of the next synthetic press */

    /* The compositor refuses a second input method.  When the previous
     * owner of the seat is still shutting down, the new input method is
     * rejected with the "unavailable" event.  The object is created again
     * after this many milliseconds.  The delay grows with every attempt,
     * another input method may stay in the way for a long time. */
    int64_t retry_at;
    int64_t retry_delay;

    /* The keyboard grab follows the activation state of the input method.
     * The compositor sends the activate and deactivate events before the
     * matching done event, so the grab is changed when the state is
     * applied. */
    int pending_activate;
    int pending_deactivate;

    /* Popup surface for receiving text_input_rectangle events (caret position). */
    struct wl_surface *popup_surface;
    struct zwp_input_popup_surface_v2 *popup;
    int32_t caret_x;
    int32_t caret_y;
    int32_t caret_width;
    int32_t caret_height;
    int has_caret;
};

/* ------------------------------------------------------------------ */
/* zwp_input_method_v2                                                 */
/* ------------------------------------------------------------------ */

/* The current time in milliseconds, used to space out the retries. */
static int64_t now_ms(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (int64_t)ts.tv_sec * 1000 + ts.tv_nsec / 1000000;
}

static void grab_keyboard(omarchy_rime_im *self);
static void release_keyboard(omarchy_rime_im *self);

static void popup_text_input_rectangle(void *data, struct zwp_input_popup_surface_v2 *popup,
                                        int32_t x, int32_t y, int32_t width, int32_t height) {
    (void)popup;
    omarchy_rime_im *self = data;
    if (!self)
        return;

    self->caret_x = x;
    self->caret_y = y;
    self->caret_width = width;
    self->caret_height = height;
    self->has_caret = 1;
}

static const struct zwp_input_popup_surface_v2_listener popup_listener = {
    .text_input_rectangle = popup_text_input_rectangle,
};

static void create_popup_surface(omarchy_rime_im *self) {
    if (!self->compositor || !self->input_method)
        return;

    self->popup_surface = wl_compositor_create_surface(self->compositor);
    if (!self->popup_surface)
        return;

    self->popup = zwp_input_method_v2_get_input_popup_surface(self->input_method, self->popup_surface);
    if (!self->popup) {
        wl_surface_destroy(self->popup_surface);
        self->popup_surface = NULL;
        return;
    }

    zwp_input_popup_surface_v2_add_listener(self->popup, &popup_listener, self);
    self->has_caret = 0;
}

static void destroy_popup_surface(omarchy_rime_im *self) {
    if (self->popup) {
        zwp_input_popup_surface_v2_destroy(self->popup);
        self->popup = NULL;
    }
    if (self->popup_surface) {
        wl_surface_destroy(self->popup_surface);
        self->popup_surface = NULL;
    }
    self->has_caret = 0;
}

static void im_activate(void *data, struct zwp_input_method_v2 *im) {
    (void)im;
    omarchy_rime_im *self = data;
    self->active = 1;
    self->pending_activate = 1;

    /* The context state belongs to the text input that is focused now.  The
     * compositor only resends surrounding_text and content_type when they
     * changed, so the previous field's values must not leak into this one.
     * The defaults are an empty surrounding text and a normal content type. */
    free(self->surrounding_text);
    free(self->pending_surrounding_text);
    self->surrounding_text = NULL;
    self->pending_surrounding_text = NULL;
    self->has_surrounding = 0;
    self->surrounding_pending = 0;
    self->content_hint = 0;
    self->content_purpose = 0;
    self->pending_content_hint = 0;
    self->pending_content_purpose = 0;
    self->content_type_pending = 0;
    self->change_cause = 0;
    self->pending_change_cause = 0;

    create_popup_surface(self);
    omarchyGoActivate();
}

static void im_deactivate(void *data, struct zwp_input_method_v2 *im) {
    (void)im;
    omarchy_rime_im *self = data;
    self->active = 0;
    self->pending_deactivate = 1;

    destroy_popup_surface(self);
    omarchyGoDeactivate();
}

static void im_surrounding_text(void *data, struct zwp_input_method_v2 *im, const char *text, uint32_t cursor, uint32_t anchor) {
    (void)im;
    omarchy_rime_im *self = data;
    if (!self)
        return;

    /* The event buffer only lives for the callback, so the text is copied
     * into the pending state.  The next done event applies it. */
    char *copy = text ? strdup(text) : NULL;
    if (text && !copy)
        return;

    free(self->pending_surrounding_text);
    self->pending_surrounding_text = copy;
    self->pending_surrounding_cursor = cursor;
    self->pending_surrounding_anchor = anchor;
    self->surrounding_pending = 1;
}

static void im_text_change_cause(void *data, struct zwp_input_method_v2 *im, uint32_t cause) {
    (void)im;
    omarchy_rime_im *self = data;
    if (!self)
        return;

    self->pending_change_cause = cause;
}

static void im_content_type(void *data, struct zwp_input_method_v2 *im, uint32_t hint, uint32_t purpose) {
    (void)im;
    omarchy_rime_im *self = data;
    if (!self)
        return;

    self->pending_content_hint = hint;
    self->pending_content_purpose = purpose;
    self->content_type_pending = 1;
}

static void im_done(void *data, struct zwp_input_method_v2 *im) {
    (void)im;
    omarchy_rime_im *self = data;
    self->serial++;

    /* surrounding_text, text_change_cause and content_type are double-buffered
     * by the protocol: the events fill the pending state and done applies it.
     * Only pass the values that were actually updated in this batch, except
     * for the change cause which the compositor sends with every commit. */
    if (self->surrounding_pending) {
        free(self->surrounding_text);
        self->surrounding_text = self->pending_surrounding_text;
        self->pending_surrounding_text = NULL;
        self->surrounding_cursor = self->pending_surrounding_cursor;
        self->surrounding_anchor = self->pending_surrounding_anchor;
        self->has_surrounding = self->surrounding_text != NULL;
        self->surrounding_pending = 0;
        omarchyGoSurroundingText(self->surrounding_text, self->surrounding_cursor, self->surrounding_anchor);
    }

    if (self->content_type_pending) {
        self->content_hint = self->pending_content_hint;
        self->content_purpose = self->pending_content_purpose;
        self->content_type_pending = 0;
        omarchyGoContentType(self->content_hint, self->content_purpose);
    }

    {
        /* The cause returns to its initial value after a done event. */
        uint32_t cause = self->pending_change_cause;
        self->change_cause = cause;
        self->pending_change_cause = 0;
        omarchyGoTextChangeCause(cause);
    }

    /* The state of the input method is applied with the done event, so the
     * keyboard grab follows the activation state. */
    if (self->pending_deactivate) {
        self->pending_deactivate = 0;
        release_keyboard(self);
    }

    if (self->pending_activate) {
        self->pending_activate = 0;
        /* There can only be one grab, so the old one is released first. */
        release_keyboard(self);
        grab_keyboard(self);
    }

    omarchyGoDone();
}

static void im_unavailable(void *data, struct zwp_input_method_v2 *im) {
    (void)im;
    omarchy_rime_im *self = data;

    /* The compositor does not accept this input method (any more).  The
     * object is dropped and created again later, otherwise the daemon
     * would stay without an input method until it is restarted. */
    release_keyboard(self);
    self->available = 0;
    self->active = 0;
    self->pending_activate = 0;
    self->pending_deactivate = 0;

    if (self->input_method) {
        zwp_input_method_v2_destroy(self->input_method);
        self->input_method = NULL;
    }

    /* Try again later, the delay grows with every attempt so that a
     * running input method is not flooded with requests. */
    self->retry_at = now_ms() + self->retry_delay;
    self->retry_delay *= 2;
    if (self->retry_delay > 30000)
        self->retry_delay = 30000;

    omarchyGoUnavailable();
}

static const struct zwp_input_method_v2_listener im_listener = {
    .activate = im_activate,
    .deactivate = im_deactivate,
    .surrounding_text = im_surrounding_text,
    .text_change_cause = im_text_change_cause,
    .content_type = im_content_type,
    .done = im_done,
    .unavailable = im_unavailable,
};

/* ------------------------------------------------------------------ */
/* zwp_input_method_keyboard_grab_v2                                   */
/* ------------------------------------------------------------------ */

static void grab_keymap(void *data, struct zwp_input_method_keyboard_grab_v2 *grab, uint32_t format, int32_t fd, uint32_t size) {
    (void)grab;
    omarchy_rime_im *self = data;

    if (format != WL_KEYBOARD_KEYMAP_FORMAT_XKB_V1) {
        close(fd);
        return;
    }

    char *map = mmap(NULL, size, PROT_READ, MAP_PRIVATE, fd, 0);
    if (map == MAP_FAILED) {
        close(fd);
        return;
    }

    if (!self->xkb_ctx)
        self->xkb_ctx = xkb_context_new(XKB_CONTEXT_NO_FLAGS);

    struct xkb_keymap *keymap = xkb_keymap_new_from_string(self->xkb_ctx, map, XKB_KEYMAP_FORMAT_TEXT_V1, XKB_KEYMAP_COMPILE_NO_FLAGS);

    if (getenv("OMARCHY_RIME_DUMP_KEYMAP")) {
        FILE *dump = fopen(getenv("OMARCHY_RIME_DUMP_KEYMAP"), "w");
        if (dump) {
            fwrite(map, 1, size, dump);
            fclose(dump);
        }
    }

    munmap(map, size);

    if (!keymap) {
        close(fd);
        omarchyGoError("failed to compile the Wayland keymap");
        return;
    }

    if (self->keymap)
        xkb_keymap_unref(self->keymap);
    if (self->xkb_state)
        xkb_state_unref(self->xkb_state);

    self->keymap = keymap;
    self->xkb_state = xkb_state_new(keymap);
    self->have_keymap = self->xkb_state != NULL;

    /* The virtual keyboard needs the keymap as well, otherwise it cannot
     * translate the keycodes we forward. */
    if (self->virtual_keyboard) {
        zwp_virtual_keyboard_v1_keymap(self->virtual_keyboard, format, fd, size);
        self->vk_has_keymap = 1;
        if (self->keymap_fd >= 0)
            close(self->keymap_fd);
        self->keymap_fd = fd;
    } else {
        close(fd);
    }
}

static void grab_key(void *data, struct zwp_input_method_keyboard_grab_v2 *grab, uint32_t serial, uint32_t time, uint32_t key, uint32_t state) {
    (void)grab;
    omarchy_rime_im *self = data;

    if (state == WL_KEYBOARD_KEY_STATE_PRESSED) {
        self->repeat_key = key;
        self->repeat_serial = serial;
        self->repeat_armed = 0;
        self->repeat_deadline = now_ms() + self->repeat_delay;
    } else if (key == self->repeat_key) {
        self->repeat_key = 0;
        self->repeat_armed = 0;
    }

    omarchyGoKey(serial, time, key, state);
}

static void grab_modifiers(void *data, struct zwp_input_method_keyboard_grab_v2 *grab, uint32_t serial, uint32_t depressed, uint32_t latched, uint32_t locked, uint32_t group) {
    (void)grab;
    (void)serial;
    omarchy_rime_im *self = data;

    self->mods_depressed = depressed;
    self->mods_latched = latched;
    self->mods_locked = locked;
    self->group = group;

    if (self->xkb_state)
        xkb_state_update_mask(self->xkb_state, depressed, latched, locked, 0, 0, group);

    omarchyGoModifiers(depressed, latched, locked, group);

    /* Do not forward modifiers to the virtual keyboard until it has a keymap.
     * The compositor will error if we send mods before keymap. */
    if (self->vk_has_keymap && self->virtual_keyboard) {
        zwp_virtual_keyboard_v1_modifiers(self->virtual_keyboard, depressed, latched, locked, group);
        self->vk_depressed = depressed;
        self->vk_latched = latched;
        self->vk_locked = locked;
        self->vk_group = group;
        self->vk_mods_valid = 1;
    } else {
        self->vk_mods_valid = 0;
    }
}

static void grab_repeat_info(void *data, struct zwp_input_method_keyboard_grab_v2 *grab, int32_t rate, int32_t delay) {
    (void)data;
    (void)grab;
    omarchy_rime_im *self = data;
    self->repeat_rate = rate;
    self->repeat_delay = delay;
}

/* Fire the synthetic key presses of a held-down key.  Called from the event
 * loop only, the repeat looks like a normal key event to the engine. */
static void fire_repeat(omarchy_rime_im *self) {
    if (!self->repeat_armed || !self->repeat_key || self->repeat_rate <= 0)
        return;

    int64_t now = now_ms();
    if (now < self->repeat_deadline)
        return;

    int interval = 1000 / self->repeat_rate;
    if (interval < 15)
        interval = 15;

    omarchyGoKey(self->repeat_serial, (uint32_t)now, self->repeat_key,
                 WL_KEYBOARD_KEY_STATE_PRESSED);
    self->repeat_deadline = now + interval;
}

/* Arm or disarm the repeat of a key: the engine consumed the press (1) so
 * holding the key has to repeat it, or it was forwarded (0) and the client
 * does the repeating. */
void omarchy_im_set_repeat_consumed(omarchy_rime_im *im, uint32_t key, int consumed) {
    if (!im || key != im->repeat_key)
        return;
    im->repeat_armed = consumed ? 1 : 0;
}

/* Stop the synthetic repeat of the key being held. */
void omarchy_im_disarm_repeat(omarchy_rime_im *im) {
    if (!im)
        return;
    im->repeat_armed = 0;
}

static const struct zwp_input_method_keyboard_grab_v2_listener grab_listener = {
    .keymap = grab_keymap,
    .key = grab_key,
    .modifiers = grab_modifiers,
    .repeat_info = grab_repeat_info,
};

/* Grab the keyboard so that the compositor routes the key events here. */
static void grab_keyboard(omarchy_rime_im *self) {
    if (!self->input_method || self->keyboard_grab)
        return;

    self->keyboard_grab = zwp_input_method_v2_grab_keyboard(self->input_method);
    if (!self->keyboard_grab) {
        omarchyGoError("failed to grab the keyboard");
        return;
    }

    zwp_input_method_keyboard_grab_v2_add_listener(self->keyboard_grab, &grab_listener, self);
}

static int forwarded_key_is_down(const omarchy_rime_im *self, uint32_t key) {
    return key < 1024 && (self->forwarded_down[key / 32] & (1u << (key % 32))) != 0;
}

static void forwarded_key_set_down(omarchy_rime_im *self, uint32_t key, int down) {
    if (key >= 1024)
        return;
    if (down)
        self->forwarded_down[key / 32] |= 1u << (key % 32);
    else
        self->forwarded_down[key / 32] &= ~(1u << (key % 32));
}

/* Leave no key or modifier held on the virtual keyboard.
 *
 * A virtual keyboard has its own state in the compositor.  If the grab goes
 * away while Ctrl is down, the physical Ctrl release is delivered to the
 * client directly, but the virtual keyboard still says Ctrl is down.  The
 * client then keeps seeing Ctrl until another modifier event happens. */
static void reset_virtual_keyboard(omarchy_rime_im *self) {
    /* The compositor rejects key and modifier events until a keymap has been
     * uploaded to the virtual keyboard and disconnects the whole Wayland
     * connection on "Mods event received before a keymap was set".
     *
     * The first activation runs release_keyboard() from im_done() before
     * grab_keyboard() has received a keymap, so there is nothing valid to
     * send yet.  Once a keymap has been installed it stays valid for the
     * lifetime of the virtual keyboard object, so vk_has_keymap is not
     * cleared here; a later grab can send modifiers right away. */
    if (self->virtual_keyboard && self->vk_has_keymap) {
        const uint32_t time = (uint32_t)now_ms();
        for (uint32_t key = 0; key < 1024; key++) {
            if (forwarded_key_is_down(self, key))
                zwp_virtual_keyboard_v1_key(self->virtual_keyboard, time, key, WL_KEYBOARD_KEY_STATE_RELEASED);
        }

        /* Caps Lock and the layout group belong to the seat and must be
         * preserved; depressed/latched modifiers must not survive a grab. */
        zwp_virtual_keyboard_v1_modifiers(self->virtual_keyboard, 0, 0, self->mods_locked, self->group);
        wl_display_flush(self->display);
    }

    memset(self->forwarded_down, 0, sizeof(self->forwarded_down));
    self->mods_depressed = 0;
    self->mods_latched = 0;
    self->vk_depressed = 0;
    self->vk_latched = 0;
    self->vk_locked = self->mods_locked;
    self->vk_group = self->group;
    self->vk_mods_valid = self->vk_has_keymap;

    if (self->xkb_state)
        xkb_state_update_mask(self->xkb_state, 0, 0, self->mods_locked, 0, 0, self->group);
}

/* Releasing the grab object gives the keyboard back to the compositor, so
 * that the keys reach the focused client (an X11 client for example). */
static void release_keyboard(omarchy_rime_im *self) {
    /* No grab, no key repeat. */
    self->repeat_key = 0;
    self->repeat_armed = 0;

    reset_virtual_keyboard(self);

    if (!self->keyboard_grab)
        return;

    zwp_input_method_keyboard_grab_v2_release(self->keyboard_grab);
    self->keyboard_grab = NULL;
}

/* ------------------------------------------------------------------ */
/* wl_registry                                                          */
/* ------------------------------------------------------------------ */

static void create_protocol_objects(omarchy_rime_im *self) {
    if (!self->input_method && self->seat && self->im_manager) {
        self->input_method = zwp_input_method_manager_v2_get_input_method(self->im_manager, self->seat);
        zwp_input_method_v2_add_listener(self->input_method, &im_listener, self);

        self->available = 1;
    }

    /* The virtual keyboard manager may show up after the input method
     * manager, so it is created separately. */
    if (!self->virtual_keyboard && self->vk_manager && self->seat) {
        self->virtual_keyboard = zwp_virtual_keyboard_manager_v1_create_virtual_keyboard(self->vk_manager, self->seat);
    }
}

/* Create the input method again after the compositor rejected it. */
static void retry_input_method(omarchy_rime_im *self) {
    if (self->input_method || !self->seat || !self->im_manager)
        return;

    if (now_ms() < self->retry_at)
        return;

    create_protocol_objects(self);
    if (self->input_method) {
        /* The compositor accepted the input method again, the next failure
         * may start with a short delay. */
        self->retry_delay = 1000;
        wl_display_flush(self->display);
    }
}

static void registry_global(void *data, struct wl_registry *registry, uint32_t name, const char *interface, uint32_t version) {
    omarchy_rime_im *self = data;

    if (strcmp(interface, "wl_seat") == 0) {
        if (!self->seat)
            self->seat = wl_registry_bind(registry, name, &wl_seat_interface, version < 5 ? version : 5);
    } else if (strcmp(interface, "wl_compositor") == 0) {
        if (!self->compositor)
            self->compositor = wl_registry_bind(registry, name, &wl_compositor_interface, version < 4 ? version : 4);
    } else if (strcmp(interface, "zwp_input_method_manager_v2") == 0) {
        if (!self->im_manager)
            self->im_manager = wl_registry_bind(registry, name, &zwp_input_method_manager_v2_interface, version < 1 ? version : 1);
    } else if (strcmp(interface, "zwp_virtual_keyboard_manager_v1") == 0) {
        if (!self->vk_manager)
            self->vk_manager = wl_registry_bind(registry, name, &zwp_virtual_keyboard_manager_v1_interface, version < 1 ? version : 1);
    }
}

static void registry_global_remove(void *data, struct wl_registry *registry, uint32_t name) {
    (void)data;
    (void)registry;
    (void)name;
}

static const struct wl_registry_listener registry_listener = {
    .global = registry_global,
    .global_remove = registry_global_remove,
};

/* ------------------------------------------------------------------ */
/* Public API                                                           */
/* ------------------------------------------------------------------ */

omarchy_rime_im *omarchy_im_connect(void) {
    omarchy_rime_im *self = calloc(1, sizeof(*self));
    if (!self)
        return NULL;

    self->keymap_fd = -1;
    self->retry_delay = 1000;

    self->display = wl_display_connect(NULL);
    if (!self->display) {
        free(self);
        return NULL;
    }

    self->registry = wl_display_get_registry(self->display);
    wl_registry_add_listener(self->registry, &registry_listener, self);

    if (wl_display_roundtrip(self->display) < 0) {
        omarchy_im_disconnect(self);
        return NULL;
    }

    /* The objects are created after the registry roundtrip so that every
     * global is known before the input method is registered. */
    create_protocol_objects(self);

    if (!self->input_method) {
        omarchyGoError("the compositor does not provide zwp_input_method_manager_v2");
        omarchy_im_disconnect(self);
        return NULL;
    }

    /* Send the requests that created the input method and wait for the
     * compositor to answer. */
    if (wl_display_flush(self->display) < 0 || wl_display_roundtrip(self->display) < 0) {
        omarchy_im_disconnect(self);
        return NULL;
    }

    return self;
}

void omarchy_im_disconnect(omarchy_rime_im *self) {
    if (!self)
        return;

    release_keyboard(self);
    if (self->virtual_keyboard)
        zwp_virtual_keyboard_v1_destroy(self->virtual_keyboard);
    if (self->input_method)
        zwp_input_method_v2_destroy(self->input_method);
    if (self->im_manager)
        zwp_input_method_manager_v2_destroy(self->im_manager);
    if (self->vk_manager)
        zwp_virtual_keyboard_manager_v1_destroy(self->vk_manager);
    if (self->seat)
        wl_seat_destroy(self->seat);
    if (self->registry)
        wl_registry_destroy(self->registry);

    if (self->xkb_state)
        xkb_state_unref(self->xkb_state);
    if (self->keymap)
        xkb_keymap_unref(self->keymap);
    if (self->xkb_ctx)
        xkb_context_unref(self->xkb_ctx);

    if (self->keymap_fd >= 0)
        close(self->keymap_fd);

    free(self->surrounding_text);
    free(self->pending_surrounding_text);

    if (self->display)
        wl_display_disconnect(self->display);

    free(self);
}

int omarchy_im_poll(omarchy_rime_im *self, int timeout_ms) {
    if (!self || !self->display)
        return -1;

    /* The compositor may have rejected the input method, in that case a
     * new one is registered. */
    retry_input_method(self);

    /* A held-down key that the engine consumed repeats at the rate the
     * compositor announced; do not sleep past the next synthetic press. */
    int64_t wait = timeout_ms;
    if (self->repeat_armed && self->repeat_key && self->repeat_rate > 0) {
        int64_t until = self->repeat_deadline - now_ms();
        if (until < 0)
            wait = 0;
        else if (until < wait)
            wait = until;
    }

    /* Prepare the display for reading.  The compositor may have queued
     * events that still have to be dispatched, in that case the call fails
     * and the events are dispatched first. */
    while (wl_display_prepare_read(self->display) != 0) {
        if (wl_display_dispatch_pending(self->display) < 0)
            return -1;
    }

    struct pollfd pfd;
    pfd.fd = wl_display_get_fd(self->display);
    pfd.events = POLLIN;
    pfd.revents = 0;

    int rc = poll(&pfd, 1, (int)wait);
    if (rc < 0) {
        wl_display_cancel_read(self->display);
        return (errno == EINTR) ? 0 : -1;
    }

    if (rc == 0) {
        wl_display_cancel_read(self->display);
        fire_repeat(self);
        return 0;
    }

    if (wl_display_read_events(self->display) < 0)
        return -1;

    if (wl_display_dispatch_pending(self->display) < 0)
        return -1;

    fire_repeat(self);
    return 1;
}

int omarchy_im_dispatch_pending(omarchy_rime_im *self) {
    if (!self || !self->display)
        return -1;
    return wl_display_dispatch_pending(self->display) < 0 ? -1 : 0;
}

int omarchy_im_flush(omarchy_rime_im *self) {
    if (!self || !self->display)
        return -1;
    return wl_display_flush(self->display);
}

int omarchy_im_is_active(const omarchy_rime_im *self) {
    return self ? self->active : 0;
}

uint32_t omarchy_im_serial(const omarchy_rime_im *self) {
    return self ? self->serial : 0;
}

int omarchy_im_has_keymap(const omarchy_rime_im *self) {
    return self ? self->have_keymap : 0;
}

uint32_t omarchy_im_keysym(const omarchy_rime_im *self, uint32_t keycode, uint32_t *out_mask) {
    if (out_mask)
        *out_mask = 0;

    if (!self || !self->xkb_state)
        return 0;

    /* Wayland uses evdev keycodes, xkbcommon expects the XKB keycode. */
    xkb_keycode_t kc = (xkb_keycode_t)(keycode + 8);

    xkb_keysym_t sym = xkb_state_key_get_one_sym(self->xkb_state, kc);

    if (getenv("OMARCHY_RIME_DEBUG"))
        fprintf(stderr, "[wl] raw keycode=%u kc=%u sym=0x%x\n", keycode, kc, sym);

    uint32_t mask = 0;
    const uint32_t pressed = XKB_STATE_MODS_DEPRESSED | XKB_STATE_MODS_LATCHED;

    if (xkb_state_mod_name_is_active(self->xkb_state, XKB_MOD_NAME_SHIFT, pressed) > 0)
        mask |= OMARCHY_MASK_SHIFT;
    if (xkb_state_mod_name_is_active(self->xkb_state, XKB_MOD_NAME_CAPS, XKB_STATE_MODS_LOCKED) > 0)
        mask |= OMARCHY_MASK_LOCK;
    if (xkb_state_mod_name_is_active(self->xkb_state, XKB_MOD_NAME_CTRL, pressed) > 0)
        mask |= OMARCHY_MASK_CONTROL;
    if (xkb_state_mod_name_is_active(self->xkb_state, XKB_MOD_NAME_ALT, pressed) > 0)
        mask |= OMARCHY_MASK_MOD1;
    if (xkb_state_mod_name_is_active(self->xkb_state, XKB_MOD_NAME_LOGO, pressed) > 0)
        mask |= OMARCHY_MASK_MOD4;

    if (out_mask)
        *out_mask = mask;

    return (uint32_t)sym;
}

void omarchy_im_commit_text(omarchy_rime_im *self, const char *utf8) {
    if (!self || !self->input_method || !utf8)
        return;

    zwp_input_method_v2_commit_string(self->input_method, utf8);
    zwp_input_method_v2_commit(self->input_method, self->serial);
    wl_display_flush(self->display);
}

void omarchy_im_set_preedit(omarchy_rime_im *self, const char *utf8, int32_t cursor_begin, int32_t cursor_end) {
    if (!self || !self->input_method || !utf8)
        return;

    zwp_input_method_v2_set_preedit_string(self->input_method, utf8, cursor_begin, cursor_end);
    zwp_input_method_v2_commit(self->input_method, self->serial);
    wl_display_flush(self->display);
}

void omarchy_im_delete_surrounding(omarchy_rime_im *self, uint32_t before_length, uint32_t after_length) {
    if (!self || !self->input_method)
        return;

    zwp_input_method_v2_delete_surrounding_text(self->input_method, before_length, after_length);
    zwp_input_method_v2_commit(self->input_method, self->serial);
    wl_display_flush(self->display);
}

void omarchy_im_forward_key(omarchy_rime_im *self, uint32_t time, uint32_t keycode, uint32_t state) {
    if (!self || !self->virtual_keyboard)
        return;

    /* Keep the modifier state of the virtual keyboard in sync with the
     * physical keyboard so that the client sees Ctrl/Alt combinations.
     * Only send modifiers if the virtual keyboard already has a keymap. */
    if (self->vk_has_keymap &&
        (!self->vk_mods_valid || self->vk_depressed != self->mods_depressed || self->vk_latched != self->mods_latched ||
         self->vk_locked != self->mods_locked || self->vk_group != self->group)) {
        zwp_virtual_keyboard_v1_modifiers(self->virtual_keyboard, self->mods_depressed, self->mods_latched, self->mods_locked, self->group);
        self->vk_depressed = self->mods_depressed;
        self->vk_latched = self->mods_latched;
        self->vk_locked = self->mods_locked;
        self->vk_group = self->group;
        self->vk_mods_valid = 1;
    } else if (!self->vk_has_keymap) {
        self->vk_mods_valid = 0;
    }

    zwp_virtual_keyboard_v1_key(self->virtual_keyboard, time, keycode, state);
    forwarded_key_set_down(self, keycode, state == WL_KEYBOARD_KEY_STATE_PRESSED);
    wl_display_flush(self->display);
}

int omarchy_im_get_caret(const omarchy_rime_im *self, int32_t *out_x, int32_t *out_y, int32_t *out_w, int32_t *out_h) {
    if (!self || !self->has_caret)
        return 0;
    if (out_x) *out_x = self->caret_x;
    if (out_y) *out_y = self->caret_y;
    if (out_w) *out_w = self->caret_width;
    if (out_h) *out_h = self->caret_height;
    return 1;
}
