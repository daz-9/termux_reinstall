#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define DRM_FORMAT_XRGB8888 0x34325258u
#define DRM_FORMAT_ARGB8888 0x34325241u
#define DRM_FORMAT_ABGR8888 0x34324241u
#define WL_OUTPUT_TRANSFORM_NORMAL 0
#define WL_OUTPUT_TRANSFORM_FLIPPED_180 6

__attribute__((constructor))
static void _tgui_fix_init(void) {
    /* Prevent child processes (quickshell, foot, rofi) from inheriting LD_PRELOAD */
    unsetenv("LD_PRELOAD");
    /* Restore LD_LIBRARY_PATH so child processes do not inherit android-egl */
    const char *orig_ld = getenv("SWAYFX_ORIG_LD_LIBRARY_PATH");
    if (orig_ld != NULL) {
        if (strcmp(orig_ld, "__UNSET__") == 0 || orig_ld[0] == '\0') {
            unsetenv("LD_LIBRARY_PATH");
        } else {
            setenv("LD_LIBRARY_PATH", orig_ld, 1);
        }
        unsetenv("SWAYFX_ORIG_LD_LIBRARY_PATH");
    }
}

void wlr_output_state_set_render_format(void *state, uint32_t format) {
    static void (*real_fn)(void *, uint32_t) = NULL;
    if (!real_fn) {
        real_fn = dlsym(RTLD_NEXT, "wlr_output_state_set_render_format");
    }
    if (format == DRM_FORMAT_XRGB8888 || format == DRM_FORMAT_ARGB8888) {
        format = DRM_FORMAT_ABGR8888;
    }
    if (real_fn) {
        real_fn(state, format);
    }
}

void wlr_output_state_set_transform(void *state, int transform) {
    static void (*real_fn)(void *, int) = NULL;
    if (!real_fn) {
        real_fn = dlsym(RTLD_NEXT, "wlr_output_state_set_transform");
    }
    const char *no_flip = getenv("SWAYFX_TGUI_NO_FLIP");
    if ((no_flip == NULL || strcmp(no_flip, "1") != 0) &&
            transform == WL_OUTPUT_TRANSFORM_NORMAL) {
        transform = WL_OUTPUT_TRANSFORM_FLIPPED_180;
    }
    if (real_fn) {
        real_fn(state, transform);
    }
}
