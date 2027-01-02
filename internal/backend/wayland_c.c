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

#define _GNU_SOURCE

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
#include <wayland-cursor.h>
#include <xkbcommon/xkbcommon.h>

#include <linux/input-event-codes.h>

#include <cairo.h>
#include <pango/pangocairo.h>

#include "input-method-unstable-v2-client-header.h"
#include "virtual-keyboard-unstable-v1-client-header.h"
#include "fractional-scale-v1-client-header.h"
#include "viewporter-client-header.h"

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
extern void omarchyGoPopupSelect(int32_t index);
extern void omarchyGoPopupPage(int32_t back);

#define OMARCHY_POPUP_MAX_BUFFERS 8

struct omarchy_rime_im;

typedef struct omarchy_popup_shm_buffer {
    struct omarchy_rime_im *owner;
    struct wl_buffer *buffer;
    void *data;
    size_t cap;
    int32_t width;
    int32_t height;
    int32_t stride;
    int in_use;
} omarchy_popup_shm_buffer;

typedef struct omarchy_popup_state {
    int configured;
    int visible;
    int mapped;
    int dirty;

    char *font_family;
    int32_t font_size;
    int32_t bar_height;
    int32_t padding;
    int32_t extra_width;
    int32_t spacing;
    int32_t label_gap;
    int32_t border_width;
    int32_t radius;
    uint32_t background;
    uint32_t border;
    uint32_t text;

    char **candidates;
    char **labels;
    int32_t count;
    int32_t highlight;
    int32_t page;
    int32_t total_pages;
    int32_t show_page;

    int32_t layout_width;
    int32_t layout_height;
    double *hit_x;
    double *hit_w;
    int32_t hit_count;
    double hit_y;
    double hit_h;
} omarchy_popup_state;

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
    struct wl_shm *shm;
    struct wl_shm_pool *popup_pool;
    struct wl_buffer *popup_buffer;
    void *popup_data;
    size_t popup_size;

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

    /* Popup surface for receiving text_input_rectangle events (caret position)
     * and for drawing the caret-mode candidate card. */
    struct wl_surface *popup_surface;
    struct zwp_input_popup_surface_v2 *popup;
    struct wp_viewport *popup_viewport;
    struct wp_fractional_scale_v1 *popup_fractional;
    struct wp_fractional_scale_manager_v1 *fractional_manager;
    struct wp_viewporter *viewporter;
    int32_t caret_x;
    int32_t caret_y;
    int32_t caret_width;
    int32_t caret_height;
    int has_caret;
    uint32_t popup_preferred_scale; /* numerator over 120 */

    /* Pointer on the popup surface (click a candidate, wheel to turn pages). */
    struct wl_pointer *pointer;
    struct wl_cursor_theme *cursor_theme;
    struct wl_surface *cursor_surface;
    int cursor_theme_size;
    double pointer_x;
    double pointer_y;
    int32_t axis_accum;
    int32_t axis_discrete_pending;

    struct omarchy_popup_state popup_state;
    omarchy_popup_shm_buffer *popup_buffers[OMARCHY_POPUP_MAX_BUFFERS];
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

static void popup_render(omarchy_rime_im *self);
static void popup_destroy_buffers(omarchy_rime_im *self);

/* ------------------------------------------------------------------ */
/* Input-method popup surface: caret rectangle + native candidate card */
/* ------------------------------------------------------------------ */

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
    if (getenv("OMARCHY_RIME_DEBUG"))
        fprintf(stderr, "[wl] text_input_rectangle x=%d y=%d w=%d h=%d\n", x, y, width, height);
}

static const struct zwp_input_popup_surface_v2_listener popup_listener = {
    .text_input_rectangle = popup_text_input_rectangle,
};

static void popup_preferred_scale(void *data, struct wp_fractional_scale_v1 *fs, uint32_t scale) {
    (void)fs;
    omarchy_rime_im *self = data;
    if (!self)
        return;
    if (scale == 0)
        scale = 120;
    if (self->popup_preferred_scale != scale) {
        self->popup_preferred_scale = scale;
        self->popup_state.dirty = 1;
    }
}

static const struct wp_fractional_scale_v1_listener popup_fractional_listener = {
    .preferred_scale = popup_preferred_scale,
};

static void popup_buffer_release(void *data, struct wl_buffer *buffer) {
    (void)buffer;
    omarchy_popup_shm_buffer *entry = data;
    if (entry)
        entry->in_use = 0;
}

static const struct wl_buffer_listener popup_buffer_listener = {
    .release = popup_buffer_release,
};

static void popup_shm_buffer_free(omarchy_popup_shm_buffer *entry) {
    if (!entry)
        return;
    if (entry->buffer)
        wl_buffer_destroy(entry->buffer);
    if (entry->data && entry->data != MAP_FAILED)
        munmap(entry->data, entry->cap);
    free(entry);
}

static void popup_destroy_buffers(omarchy_rime_im *self) {
    for (int i = 0; i < OMARCHY_POPUP_MAX_BUFFERS; i++) {
        if (self->popup_buffers[i]) {
            popup_shm_buffer_free(self->popup_buffers[i]);
            self->popup_buffers[i] = NULL;
        }
    }
}

static omarchy_popup_shm_buffer *popup_acquire_buffer(omarchy_rime_im *self, int32_t width, int32_t height) {
    if (!self->shm || width <= 0 || height <= 0)
        return NULL;

    size_t stride = (size_t)width * 4;
    size_t size = stride * (size_t)height;

    /* Reuse a free buffer of the same size. */
    for (int i = 0; i < OMARCHY_POPUP_MAX_BUFFERS; i++) {
        omarchy_popup_shm_buffer *entry = self->popup_buffers[i];
        if (entry && !entry->in_use && entry->width == width && entry->height == height) {
            entry->in_use = 1;
            return entry;
        }
    }

    /* Otherwise reuse an empty slot, or replace a free buffer of another size. */
    int slot = -1;
    for (int i = 0; i < OMARCHY_POPUP_MAX_BUFFERS; i++) {
        if (!self->popup_buffers[i]) {
            slot = i;
            break;
        }
    }
    if (slot < 0) {
        for (int i = 0; i < OMARCHY_POPUP_MAX_BUFFERS; i++) {
            if (!self->popup_buffers[i]->in_use) {
                popup_shm_buffer_free(self->popup_buffers[i]);
                self->popup_buffers[i] = NULL;
                slot = i;
                break;
            }
        }
    }
    if (slot < 0)
        return NULL;

    int fd = memfd_create("omarchy-rime-popup", MFD_CLOEXEC);
    if (fd < 0)
        return NULL;
    if (ftruncate(fd, (off_t)size) < 0) {
        close(fd);
        return NULL;
    }
    void *data = mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    if (data == MAP_FAILED) {
        close(fd);
        return NULL;
    }
    struct wl_shm_pool *pool = wl_shm_create_pool(self->shm, fd, (int)size);
    if (!pool) {
        munmap(data, size);
        close(fd);
        return NULL;
    }
    struct wl_buffer *buffer = wl_shm_pool_create_buffer(pool, 0, width, height, (int)stride, WL_SHM_FORMAT_ARGB8888);
    wl_shm_pool_destroy(pool);
    close(fd);
    if (!buffer) {
        munmap(data, size);
        return NULL;
    }

    omarchy_popup_shm_buffer *entry = calloc(1, sizeof(*entry));
    if (!entry) {
        wl_buffer_destroy(buffer);
        munmap(data, size);
        return NULL;
    }
    entry->owner = self;
    entry->buffer = buffer;
    entry->data = data;
    entry->cap = size;
    entry->width = width;
    entry->height = height;
    entry->stride = (int32_t)stride;
    entry->in_use = 1;
    wl_buffer_add_listener(buffer, &popup_buffer_listener, entry);
    self->popup_buffers[slot] = entry;
    return entry;
}

static void popup_rounded_rect(cairo_t *cr, double x, double y, double w, double h, double r) {
    if (w <= 0 || h <= 0)
        return;
    if (r > w / 2.0)
        r = w / 2.0;
    if (r > h / 2.0)
        r = h / 2.0;
    if (r <= 0) {
        cairo_rectangle(cr, x, y, w, h);
        return;
    }
    const double pi = 3.14159265358979323846;
    cairo_new_sub_path(cr);
    cairo_arc(cr, x + w - r, y + r, r, -pi / 2.0, 0);
    cairo_arc(cr, x + w - r, y + h - r, r, 0, pi / 2.0);
    cairo_arc(cr, x + r, y + h - r, r, pi / 2.0, pi);
    cairo_arc(cr, x + r, y + r, r, pi, 3.0 * pi / 2.0);
    cairo_close_path(cr);
}

static void popup_set_source(cairo_t *cr, uint32_t color) {
    double a = (double)(color & 0xff) / 255.0;
    double r = (double)((color >> 24) & 0xff) / 255.0;
    double g = (double)((color >> 16) & 0xff) / 255.0;
    double b = (double)((color >> 8) & 0xff) / 255.0;
    cairo_set_source_rgba(cr, r, g, b, a);
}

static PangoFontDescription *popup_font_description(const omarchy_popup_state *p) {
    PangoFontDescription *desc = pango_font_description_new();
    const char *family = (p->font_family && p->font_family[0]) ? p->font_family : "monospace";
    pango_font_description_set_family(desc, family);
    pango_font_description_set_absolute_size(desc, (double)(p->font_size > 0 ? p->font_size : 12) * PANGO_SCALE);
    pango_font_description_set_weight(desc, PANGO_WEIGHT_NORMAL);
    return desc;
}

static PangoLayout *popup_make_layout(cairo_t *cr, PangoFontDescription *desc, const char *text, int underline) {
    PangoLayout *layout = pango_cairo_create_layout(cr);
    pango_layout_set_font_description(layout, desc);
    pango_layout_set_text(layout, text ? text : "", -1);
    if (underline) {
        PangoAttrList *attrs = pango_attr_list_new();
        pango_attr_list_insert(attrs, pango_attr_underline_new(PANGO_UNDERLINE_SINGLE));
        pango_layout_set_attributes(layout, attrs);
        pango_attr_list_unref(attrs);
    }
    return layout;
}

static void popup_item_label(const omarchy_popup_state *p, int i, char *buffer, size_t size) {
    if (p->labels && i < (int)p->count && p->labels[i] && p->labels[i][0]) {
        snprintf(buffer, size, "%s", p->labels[i]);
    } else {
        snprintf(buffer, size, "%d", i + 1);
    }
}

static void popup_layout_metrics(omarchy_rime_im *self, cairo_t *cr, PangoFontDescription *desc,
                                 int32_t *label_w, int32_t *label_h, int32_t *value_w, int32_t *value_h,
                                 int32_t *page_w, int32_t *page_h, double *out_row_w) {
    omarchy_popup_state *p = &self->popup_state;
    double row_w = 0;
    for (int i = 0; i < p->count; i++) {
        char fallback[32];
        popup_item_label(p, i, fallback, sizeof(fallback));
        PangoLayout *l = popup_make_layout(cr, desc, fallback, 0);
        int w = 0, h = 0;
        pango_layout_get_pixel_size(l, &w, &h);
        label_w[i] = w;
        label_h[i] = h;
        g_object_unref(l);

        l = popup_make_layout(cr, desc, p->candidates[i] ? p->candidates[i] : "", 0);
        pango_layout_get_pixel_size(l, &w, &h);
        value_w[i] = w;
        value_h[i] = h;
        g_object_unref(l);

        row_w += label_w[i] + p->label_gap + value_w[i];
        if (i + 1 < p->count)
            row_w += p->spacing;
    }
    *page_w = 0;
    *page_h = 0;
    if (p->show_page) {
        char page_text[64];
        snprintf(page_text, sizeof(page_text), "\xe2\x80\xb9%d/%d\xe2\x80\xba", p->page, p->total_pages);
        if (p->count > 0)
            row_w += p->spacing;
        PangoLayout *l = popup_make_layout(cr, desc, page_text, 0);
        pango_layout_get_pixel_size(l, page_w, page_h);
        g_object_unref(l);
        row_w += *page_w;
    }
    *out_row_w = row_w;
}

static void popup_render(omarchy_rime_im *self) {
    omarchy_popup_state *p = &self->popup_state;
    if (!self->popup_surface) {
        p->dirty = 0;
        p->mapped = 0;
        return;
    }
    if (!p->configured || !p->visible || p->count <= 0) {
        p->dirty = 0;
        if (p->mapped) {
            wl_surface_attach(self->popup_surface, NULL, 0, 0);
            wl_surface_commit(self->popup_surface);
            p->mapped = 0;
        }
        return;
    }

    const double scale = self->popup_viewport
        ? (self->popup_preferred_scale > 0 ? (double)self->popup_preferred_scale / 120.0 : 1.0)
        : 1.0;
    const int32_t count = p->count;

    int32_t *label_w = calloc((size_t)count, sizeof(int32_t));
    int32_t *label_h = calloc((size_t)count, sizeof(int32_t));
    int32_t *value_w = calloc((size_t)count, sizeof(int32_t));
    int32_t *value_h = calloc((size_t)count, sizeof(int32_t));
    if (!label_w || !label_h || !value_w || !value_h) {
        free(label_w);
        free(label_h);
        free(value_w);
        free(value_h);
        return;
    }

    PangoFontDescription *desc = popup_font_description(p);
    cairo_surface_t *measure_surface = cairo_image_surface_create(CAIRO_FORMAT_ARGB32, 1, 1);
    cairo_t *measure_cr = cairo_create(measure_surface);
    cairo_scale(measure_cr, scale, scale);
    int32_t page_w = 0, page_h = 0;
    double row_w = 0;
    popup_layout_metrics(self, measure_cr, desc, label_w, label_h, value_w, value_h, &page_w, &page_h, &row_w);
    cairo_destroy(measure_cr);
    cairo_surface_destroy(measure_surface);

    const int32_t width = (int32_t)ceil(row_w + p->padding * 2 + p->extra_width);
    const int32_t height = p->bar_height + p->padding * 2;
    if (width <= 0 || height <= 0) {
        pango_font_description_free(desc);
        free(label_w);
        free(label_h);
        free(value_w);
        free(value_h);
        return;
    }

    /* Hit rectangles are in surface-local (logical) coordinates. */
    double *hit_x = realloc(p->hit_x, (size_t)count * sizeof(double));
    double *hit_w = realloc(p->hit_w, (size_t)count * sizeof(double));
    if (!hit_x || !hit_w) {
        if (hit_x) p->hit_x = hit_x;
        if (hit_w) p->hit_w = hit_w;
        pango_font_description_free(desc);
        free(label_w);
        free(label_h);
        free(value_w);
        free(value_h);
        return;
    }
    p->hit_x = hit_x;
    p->hit_w = hit_w;
    const double row_x = (width - row_w) / 2.0;
    const double row_y = (height - p->bar_height) / 2.0;
    double cursor_x = row_x;
    for (int i = 0; i < count; i++) {
        double item_w = label_w[i] + p->label_gap + value_w[i];
        hit_x[i] = cursor_x;
        hit_w[i] = item_w;
        cursor_x += item_w + p->spacing;
    }
    p->hit_count = count;
    p->hit_y = row_y;
    p->hit_h = p->bar_height;

    int32_t buf_w = (int32_t)ceil((double)width * scale);
    int32_t buf_h = (int32_t)ceil((double)height * scale);
    if (buf_w < 1) buf_w = 1;
    if (buf_h < 1) buf_h = 1;
    omarchy_popup_shm_buffer *entry = popup_acquire_buffer(self, buf_w, buf_h);
    if (!entry) {
        /* Leave dirty set: the next poll retries once a buffer is free. */
        pango_font_description_free(desc);
        free(label_w);
        free(label_h);
        free(value_w);
        free(value_h);
        return;
    }

    memset(entry->data, 0, entry->cap);
    cairo_surface_t *surface = cairo_image_surface_create_for_data(entry->data, CAIRO_FORMAT_ARGB32, buf_w, buf_h, entry->stride);
    cairo_t *cr = cairo_create(surface);
    cairo_scale(cr, scale, scale);

    /* Card background (rounded) and border. */
    double radius = p->radius;
    if (radius > width / 2.0) radius = width / 2.0;
    if (radius > height / 2.0) radius = height / 2.0;
    popup_rounded_rect(cr, 0, 0, width, height, radius);
    popup_set_source(cr, p->background);
    cairo_fill(cr);
    if (p->border_width > 0) {
        double bw = p->border_width;
        if (bw > width) bw = width;
        if (bw > height) bw = height;
        double br = radius - bw / 2.0;
        if (br < 0) br = 0;
        popup_rounded_rect(cr, bw / 2.0, bw / 2.0, width - bw, height - bw, br);
        popup_set_source(cr, p->border);
        cairo_set_line_width(cr, bw);
        cairo_stroke(cr);
    }

    /* Candidates: selection label + text, black, selected value underlined. */
    cursor_x = row_x;
    for (int i = 0; i < count; i++) {
        char fallback[32];
        popup_item_label(p, i, fallback, sizeof(fallback));
        PangoLayout *label = popup_make_layout(cr, desc, fallback, 0);
        double y = row_y + (p->bar_height - label_h[i]) / 2.0;
        cairo_move_to(cr, cursor_x, y);
        popup_set_source(cr, p->text);
        pango_cairo_show_layout(cr, label);
        g_object_unref(label);

        double value_x = cursor_x + label_w[i] + p->label_gap;
        PangoLayout *value = popup_make_layout(cr, desc, p->candidates[i] ? p->candidates[i] : "", i == p->highlight);
        y = row_y + (p->bar_height - value_h[i]) / 2.0;
        cairo_move_to(cr, value_x, y);
        popup_set_source(cr, p->text);
        pango_cairo_show_layout(cr, value);
        g_object_unref(value);

        cursor_x += label_w[i] + p->label_gap + value_w[i] + p->spacing;
    }

    if (p->show_page) {
        char page_text[64];
        snprintf(page_text, sizeof(page_text), "\xe2\x80\xb9%d/%d\xe2\x80\xba", p->page, p->total_pages);
        PangoLayout *page_layout = popup_make_layout(cr, desc, page_text, 0);
        double page_x = row_x + row_w - page_w;
        double page_y = row_y + (p->bar_height - page_h) / 2.0;
        cairo_move_to(cr, page_x, page_y);
        popup_set_source(cr, p->text);
        pango_cairo_show_layout(cr, page_layout);
        g_object_unref(page_layout);
    }

    cairo_destroy(cr);
    cairo_surface_destroy(surface);
    pango_font_description_free(desc);
    free(label_w);
    free(label_h);
    free(value_w);
    free(value_h);

    p->layout_width = width;
    p->layout_height = height;

    wl_surface_attach(self->popup_surface, entry->buffer, 0, 0);
    if (self->popup_viewport) {
        wp_viewport_set_source(self->popup_viewport,
                               wl_fixed_from_double(0), wl_fixed_from_double(0),
                               wl_fixed_from_double((double)width * scale),
                               wl_fixed_from_double((double)height * scale));
        wp_viewport_set_destination(self->popup_viewport, width, height);
    }
    wl_surface_damage_buffer(self->popup_surface, 0, 0, buf_w, buf_h);
    wl_surface_commit(self->popup_surface);
    p->mapped = 1;
    p->dirty = 0;
}

static void popup_state_free(omarchy_rime_im *self) {
    omarchy_popup_state *p = &self->popup_state;
    if (p->font_family)
        free(p->font_family);
    p->font_family = NULL;
    for (int i = 0; i < p->count; i++) {
        free(p->candidates ? p->candidates[i] : NULL);
        free(p->labels ? p->labels[i] : NULL);
    }
    free(p->candidates);
    free(p->labels);
    p->candidates = NULL;
    p->labels = NULL;
    p->count = 0;
    free(p->hit_x);
    free(p->hit_w);
    p->hit_x = NULL;
    p->hit_w = NULL;
    p->hit_count = 0;
    p->configured = 0;
}

/* ------------------------------------------------------------------ */
/* Pointer handling on the popup surface                               */
/* ------------------------------------------------------------------ */

static void popup_set_cursor(omarchy_rime_im *self, struct wl_pointer *pointer, uint32_t serial) {
    if (!self->shm || !self->compositor || !self->pointer || !pointer)
        return;
    int scale = (int)((self->popup_preferred_scale + 59) / 120);
    if (scale < 1)
        scale = 1;
    if (!self->cursor_theme) {
        self->cursor_theme_size = 24 * scale;
        self->cursor_theme = wl_cursor_theme_load(NULL, self->cursor_theme_size, self->shm);
    }
    if (!self->cursor_theme)
        return;
    struct wl_cursor *cursor = wl_cursor_theme_get_cursor(self->cursor_theme, "hand2");
    if (!cursor)
        cursor = wl_cursor_theme_get_cursor(self->cursor_theme, "pointer");
    if (!cursor)
        cursor = wl_cursor_theme_get_cursor(self->cursor_theme, "left_ptr");
    if (!cursor || cursor->image_count == 0)
        return;
    struct wl_cursor_image *image = cursor->images[0];
    if (!self->cursor_surface) {
        self->cursor_surface = wl_compositor_create_surface(self->compositor);
        if (!self->cursor_surface)
            return;
    }
    int cursor_scale = self->cursor_theme_size / 24;
    if (cursor_scale < 1) cursor_scale = 1;
    wl_surface_set_buffer_scale(self->cursor_surface, cursor_scale);
    wl_surface_attach(self->cursor_surface, wl_cursor_image_get_buffer(image), 0, 0);
    wl_surface_damage_buffer(self->cursor_surface, 0, 0, image->width, image->height);
    wl_surface_commit(self->cursor_surface);
    wl_pointer_set_cursor(pointer, serial, self->cursor_surface,
                          image->hotspot_x / cursor_scale, image->hotspot_y / cursor_scale);
}

static void pointer_enter(void *data, struct wl_pointer *pointer, uint32_t serial,
                          struct wl_surface *surface, wl_fixed_t sx, wl_fixed_t sy) {
    omarchy_rime_im *self = data;
    if (!self || surface != self->popup_surface)
        return;
    self->pointer_x = wl_fixed_to_double(sx);
    self->pointer_y = wl_fixed_to_double(sy);
    popup_set_cursor(self, pointer, serial);
}

static void pointer_leave(void *data, struct wl_pointer *pointer,
                          uint32_t serial, struct wl_surface *surface) {
    (void)data;
    (void)pointer;
    (void)serial;
    (void)surface;
}

static void pointer_motion(void *data, struct wl_pointer *pointer, uint32_t time,
                           wl_fixed_t sx, wl_fixed_t sy) {
    (void)pointer;
    (void)time;
    omarchy_rime_im *self = data;
    if (!self)
        return;
    self->pointer_x = wl_fixed_to_double(sx);
    self->pointer_y = wl_fixed_to_double(sy);
}

static void pointer_button(void *data, struct wl_pointer *pointer, uint32_t serial,
                           uint32_t time, uint32_t button, uint32_t state) {
    (void)pointer;
    (void)serial;
    (void)time;
    omarchy_rime_im *self = data;
    if (!self || button != BTN_LEFT || state != WL_POINTER_BUTTON_STATE_PRESSED)
        return;
    omarchy_popup_state *p = &self->popup_state;
    if (!p->visible || !p->mapped || p->hit_count <= 0)
        return;
    if (self->pointer_y < p->hit_y || self->pointer_y >= p->hit_y + p->hit_h)
        return;
    for (int i = 0; i < p->hit_count && i < p->count; i++) {
        if (self->pointer_x >= p->hit_x[i] && self->pointer_x < p->hit_x[i] + p->hit_w[i]) {
            omarchyGoPopupSelect(i);
            return;
        }
    }
}

static void pointer_turn_page(omarchy_rime_im *self, int32_t direction) {
    if (direction == 0)
        return;
    /* Wayland axis: positive scrolls down (previous page); negative scrolls
     * up (next page), matching the bar widget's wheel handling. */
    omarchyGoPopupPage(direction > 0 ? 1 : 0);
}

static void pointer_axis(void *data, struct wl_pointer *pointer, uint32_t time,
                         uint32_t axis, wl_fixed_t value) {
    (void)pointer;
    (void)time;
    omarchy_rime_im *self = data;
    if (!self || axis != WL_POINTER_AXIS_VERTICAL_SCROLL)
        return;
    omarchy_popup_state *p = &self->popup_state;
    if (!p->visible || !p->mapped)
        return;
    if (self->axis_discrete_pending != 0) {
        int32_t steps = self->axis_discrete_pending;
        self->axis_discrete_pending = 0;
        self->axis_accum = 0;
        pointer_turn_page(self, steps > 0 ? 1 : -1);
        return;
    }
    self->axis_accum += value;
    const int32_t threshold = 10 * 256; /* one wheel notch in wl_fixed units */
    if (self->axis_accum >= threshold) {
        self->axis_accum = 0;
        pointer_turn_page(self, 1);
    } else if (self->axis_accum <= -threshold) {
        self->axis_accum = 0;
        pointer_turn_page(self, -1);
    }
}

static void pointer_frame(void *data, struct wl_pointer *pointer) {
    (void)data;
    (void)pointer;
}

static void pointer_axis_source(void *data, struct wl_pointer *pointer, uint32_t axis_source) {
    (void)data;
    (void)pointer;
    (void)axis_source;
}

static void pointer_axis_stop(void *data, struct wl_pointer *pointer, uint32_t time, uint32_t axis) {
    (void)pointer;
    (void)time;
    omarchy_rime_im *self = data;
    if (!self)
        return;
    if (axis == WL_POINTER_AXIS_VERTICAL_SCROLL)
        self->axis_accum = 0;
}

static void pointer_axis_discrete(void *data, struct wl_pointer *pointer, uint32_t axis, int32_t discrete) {
    (void)pointer;
    omarchy_rime_im *self = data;
    if (!self || axis != WL_POINTER_AXIS_VERTICAL_SCROLL)
        return;
    self->axis_discrete_pending = discrete;
}

static const struct wl_pointer_listener pointer_listener = {
    .enter = pointer_enter,
    .leave = pointer_leave,
    .motion = pointer_motion,
    .button = pointer_button,
    .axis = pointer_axis,
    .frame = pointer_frame,
    .axis_source = pointer_axis_source,
    .axis_stop = pointer_axis_stop,
    .axis_discrete = pointer_axis_discrete,
};

static void seat_capabilities(void *data, struct wl_seat *seat, uint32_t caps) {
    omarchy_rime_im *self = data;
    if (!self)
        return;
    int has_pointer = (caps & WL_SEAT_CAPABILITY_POINTER) != 0;
    if (has_pointer && !self->pointer) {
        self->pointer = wl_seat_get_pointer(seat);
        if (self->pointer)
            wl_pointer_add_listener(self->pointer, &pointer_listener, self);
    } else if (!has_pointer && self->pointer) {
        wl_pointer_destroy(self->pointer);
        self->pointer = NULL;
    }
}

static void seat_name(void *data, struct wl_seat *seat, const char *name) {
    (void)data;
    (void)seat;
    (void)name;
}

static const struct wl_seat_listener seat_listener = {
    .capabilities = seat_capabilities,
    .name = seat_name,
};

static void destroy_cursor(omarchy_rime_im *self) {
    if (self->cursor_surface) {
        wl_surface_destroy(self->cursor_surface);
        self->cursor_surface = NULL;
    }
    if (self->cursor_theme) {
        wl_cursor_theme_destroy(self->cursor_theme);
        self->cursor_theme = NULL;
    }
    self->cursor_theme_size = 0;
}

static void destroy_popup_surface(omarchy_rime_im *self);

static void create_popup_surface(omarchy_rime_im *self) {
    if (!self->compositor || !self->input_method)
        return;

    if (self->popup_surface)
        destroy_popup_surface(self);

    self->popup_surface = wl_compositor_create_surface(self->compositor);
    if (!self->popup_surface)
        return;
    wl_surface_set_buffer_scale(self->popup_surface, 1);

    if (self->viewporter) {
        self->popup_viewport = wp_viewporter_get_viewport(self->viewporter, self->popup_surface);
    }
    self->popup = zwp_input_method_v2_get_input_popup_surface(self->input_method, self->popup_surface);
    if (!self->popup) {
        if (self->popup_viewport) {
            wp_viewport_destroy(self->popup_viewport);
            self->popup_viewport = NULL;
        }
        wl_surface_destroy(self->popup_surface);
        self->popup_surface = NULL;
        return;
    }
    zwp_input_popup_surface_v2_add_listener(self->popup, &popup_listener, self);

    if (self->fractional_manager) {
        self->popup_fractional = wp_fractional_scale_manager_v1_get_fractional_scale(
            self->fractional_manager, self->popup_surface);
        if (self->popup_fractional)
            wp_fractional_scale_v1_add_listener(self->popup_fractional, &popup_fractional_listener, self);
    }

    self->has_caret = 0;
    self->popup_preferred_scale = 120;
    self->popup_state.mapped = 0;
    self->popup_state.visible = 0;
    self->popup_state.dirty = 0;
    self->popup_state.hit_count = 0;
}

static void destroy_popup_surface(omarchy_rime_im *self) {
    if (!self)
        return;
    if (self->popup_fractional) {
        wp_fractional_scale_v1_destroy(self->popup_fractional);
        self->popup_fractional = NULL;
    }
    if (self->popup_viewport) {
        wp_viewport_destroy(self->popup_viewport);
        self->popup_viewport = NULL;
    }
    if (self->popup) {
        zwp_input_popup_surface_v2_destroy(self->popup);
        self->popup = NULL;
    }
    if (self->popup_surface) {
        wl_surface_destroy(self->popup_surface);
        self->popup_surface = NULL;
    }
    popup_destroy_buffers(self);
    self->has_caret = 0;
    self->popup_state.mapped = 0;
    self->popup_state.visible = 0;
    self->popup_state.dirty = 0;
    self->popup_state.hit_count = 0;
    self->popup_preferred_scale = 120;
    self->axis_accum = 0;
    self->axis_discrete_pending = 0;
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
        if (!self->seat) {
            self->seat = wl_registry_bind(registry, name, &wl_seat_interface, version < 5 ? version : 5);
            if (self->seat)
                wl_seat_add_listener(self->seat, &seat_listener, self);
        }
    } else if (strcmp(interface, "wp_fractional_scale_manager_v1") == 0) {
        if (!self->fractional_manager)
            self->fractional_manager = wl_registry_bind(registry, name, &wp_fractional_scale_manager_v1_interface, 1);
    } else if (strcmp(interface, "wp_viewporter") == 0) {
        if (!self->viewporter)
            self->viewporter = wl_registry_bind(registry, name, &wp_viewporter_interface, 1);
    } else if (strcmp(interface, "wl_compositor") == 0) {
        if (!self->compositor)
            self->compositor = wl_registry_bind(registry, name, &wl_compositor_interface, version < 4 ? version : 4);
    } else if (strcmp(interface, "wl_shm") == 0) {
        if (!self->shm)
            self->shm = wl_registry_bind(registry, name, &wl_shm_interface, 1);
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
    destroy_popup_surface(self);
    popup_state_free(self);
    destroy_cursor(self);
    if (self->pointer) {
        wl_pointer_destroy(self->pointer);
        self->pointer = NULL;
    }
    if (self->fractional_manager) {
        wp_fractional_scale_manager_v1_destroy(self->fractional_manager);
        self->fractional_manager = NULL;
    }
    if (self->viewporter) {
        wp_viewporter_destroy(self->viewporter);
        self->viewporter = NULL;
    }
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


/* ------------------------------------------------------------------ */
/* Native caret candidate popup                                        */
/* ------------------------------------------------------------------ */

static char **popup_parse_strings(const char *buf, size_t len, int32_t count) {
    if (count <= 0)
        return NULL;
    char **out = calloc((size_t)count, sizeof(char *));
    if (!out)
        return NULL;
    const char *p = buf;
    size_t remain = buf ? len : 0;
    for (int32_t i = 0; i < count; i++) {
        if (!p || remain == 0) {
            out[i] = strdup("");
            continue;
        }
        const char *nul = memchr(p, '\0', remain);
        size_t l = nul ? (size_t)(nul - p) : remain;
        out[i] = malloc(l + 1);
        if (out[i]) {
            memcpy(out[i], p, l);
            out[i][l] = '\0';
        }
        if (nul) {
            size_t step = l + 1;
            p += step;
            remain -= step;
        } else {
            p = NULL;
            remain = 0;
        }
    }
    return out;
}

static void popup_free_strings(char **arr, int32_t count) {
    if (!arr)
        return;
    for (int32_t i = 0; i < count; i++)
        free(arr[i]);
    free(arr);
}

static int popup_strings_equal(char **a, const char *b, int32_t count, size_t blen) {
    /* Compare stored strings against the NUL-separated buffer b. */
    const char *p = b;
    size_t remain = blen;
    for (int32_t i = 0; i < count; i++) {
        if (!p || remain == 0)
            return 0;
        const char *nul = memchr(p, '\0', remain);
        size_t l = nul ? (size_t)(nul - p) : remain;
        const char *stored = a && a[i] ? a[i] : "";
        size_t sl = strlen(stored);
        if (sl != l || memcmp(stored, p, l) != 0)
            return 0;
        if (nul) {
            size_t step = l + 1;
            p += step;
            remain -= step;
        } else {
            p = NULL;
            remain = 0;
        }
    }
    return 1;
}

void omarchy_im_popup_update(omarchy_rime_im *self,
                             const char *font_family, int32_t font_size, int32_t bar_height,
                             int32_t padding, int32_t extra_width, int32_t spacing, int32_t label_gap,
                             int32_t border_width, int32_t radius,
                             uint32_t background, uint32_t border, uint32_t text,
                             const char *candidates, size_t candidates_len,
                             const char *labels, size_t labels_len,
                             int32_t count, int32_t highlight,
                             int32_t page, int32_t total_pages, int32_t show_page) {
    if (!self)
        return;
    omarchy_popup_state *p = &self->popup_state;
    if (count < 0)
        count = 0;
    if (font_size <= 0)
        font_size = 12;
    if (bar_height <= 0)
        bar_height = 26;
    if (padding < 0)
        padding = 0;
    if (extra_width < 0)
        extra_width = 0;
    if (spacing < 0)
        spacing = 0;
    if (label_gap < 0)
        label_gap = 0;
    if (border_width < 0)
        border_width = 0;
    if (radius < 0)
        radius = 0;

    const char *family = (font_family && font_family[0]) ? font_family : "monospace";
    int changed = 0;
    if (!p->configured ||
        !p->font_family || strcmp(p->font_family, family) != 0 ||
        p->font_size != font_size || p->bar_height != bar_height ||
        p->padding != padding || p->extra_width != extra_width ||
        p->spacing != spacing || p->label_gap != label_gap ||
        p->border_width != border_width || p->radius != radius ||
        p->background != background || p->border != border || p->text != text) {
        changed = 1;
    }
    int was_visible = p->visible;
    int had_count = p->count;
    if ((count > 0) != p->visible) {
        changed = 1;
    }
    if (count != p->count || highlight != p->highlight ||
        page != p->page || total_pages != p->total_pages || show_page != p->show_page) {
        changed = 1;
    }
    if (count > 0 && (!popup_strings_equal(p->candidates, candidates, count, candidates_len) ||
                      !popup_strings_equal(p->labels, labels, count, labels_len))) {
        changed = 1;
    }

    if (!changed && !p->dirty)
        return;

    /* Replace the style. */
    free(p->font_family);
    p->font_family = strdup(family);
    p->font_size = font_size;
    p->bar_height = bar_height;
    p->padding = padding;
    p->extra_width = extra_width;
    p->spacing = spacing;
    p->label_gap = label_gap;
    p->border_width = border_width;
    p->radius = radius;
    p->background = background;
    p->border = border;
    p->text = text;

    /* Replace the content. */
    popup_free_strings(p->candidates, p->count);
    popup_free_strings(p->labels, p->count);
    p->candidates = popup_parse_strings(candidates, candidates_len, count);
    p->labels = popup_parse_strings(labels, labels_len, count);
    p->count = p->candidates ? count : 0;
    if (!p->candidates)
        p->labels = NULL;
    p->highlight = highlight;
    p->page = page;
    p->total_pages = total_pages;
    p->show_page = show_page;
    p->configured = 1;
    p->visible = p->count > 0;
    p->dirty = 1;
    (void)was_visible;
    (void)had_count;

    if (p->visible && self->popup_surface) {
        popup_render(self);
    } else if (!p->visible && p->mapped && self->popup_surface) {
        wl_surface_attach(self->popup_surface, NULL, 0, 0);
        wl_surface_commit(self->popup_surface);
        p->mapped = 0;
        p->dirty = 0;
        p->hit_count = 0;
    }
    if (self->display)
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
