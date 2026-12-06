/*
 * Standalone read-only capability probe for Path 2A (Android Native EGL + AHB).
 * Compile:
 *   cc -O2 -Wall -Wextra daemons/native/android_egl_probe.c -ldl -o "$TMPDIR/android_egl_probe"
 * Run:
 *   "$TMPDIR/android_egl_probe"
 */

#include <dlfcn.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

typedef void *EGLDisplay;
typedef void *EGLContext;
typedef void *EGLSurface;
typedef void *EGLConfig;
typedef unsigned int EGLBoolean;
typedef int EGLint;

#define EGL_DEFAULT_DISPLAY ((void *)0)
#define EGL_NO_CONTEXT ((EGLContext)0)
#define EGL_NO_SURFACE ((EGLSurface)0)
#define EGL_NO_DISPLAY ((EGLDisplay)0)
#define EGL_VENDOR 0x3053
#define EGL_VERSION 0x3054
#define EGL_EXTENSIONS 0x3055
#define EGL_OPENGL_ES2_BIT 0x0004
#define EGL_RENDERABLE_TYPE 0x3040
#define EGL_CONTEXT_CLIENT_VERSION 0x3098
#define EGL_NONE 0x3038
#define EGL_OPENGL_ES_API 0x30A0

#define GL_VENDOR 0x1F00
#define GL_RENDERER 0x1F01
#define GL_VERSION 0x1F02
#define GL_EXTENSIONS 0x1F03

static int has_ext(const char *exts, const char *needle) {
    if (!exts || !needle) {
        return 0;
    }
    const char *p = exts;
    size_t nlen = strlen(needle);
    while ((p = strstr(p, needle)) != NULL) {
        int left_ok = (p == exts || p[-1] == ' ');
        int right_ok = (p[nlen] == '\0' || p[nlen] == ' ');
        if (left_ok && right_ok) {
            return 1;
        }
        p += nlen;
    }
    return 0;
}

int main(void) {
    void *egl = dlopen("/system/lib64/libEGL.so", RTLD_NOW | RTLD_LOCAL);
    void *gles = dlopen("/system/lib64/libGLESv2.so", RTLD_NOW | RTLD_LOCAL);
    void *android = dlopen("libandroid.so", RTLD_NOW | RTLD_LOCAL);
    if (!egl || !gles) {
        fprintf(stderr, "dlopen failed: egl=%p gles=%p (%s)\n", egl, gles, dlerror());
        return 1;
    }

    EGLDisplay (*p_eglGetDisplay)(void *) = dlsym(egl, "eglGetDisplay");
    EGLBoolean (*p_eglInitialize)(EGLDisplay, EGLint *, EGLint *) = dlsym(egl, "eglInitialize");
    const char *(*p_eglQueryString)(EGLDisplay, EGLint) = dlsym(egl, "eglQueryString");
    EGLBoolean (*p_eglBindAPI)(unsigned int) = dlsym(egl, "eglBindAPI");
    EGLBoolean (*p_eglChooseConfig)(EGLDisplay, const EGLint *, EGLConfig *, EGLint, EGLint *) =
        dlsym(egl, "eglChooseConfig");
    EGLContext (*p_eglCreateContext)(EGLDisplay, EGLConfig, EGLContext, const EGLint *) =
        dlsym(egl, "eglCreateContext");
    EGLBoolean (*p_eglMakeCurrent)(EGLDisplay, EGLSurface, EGLSurface, EGLContext) =
        dlsym(egl, "eglMakeCurrent");
    void *(*p_eglGetProcAddress)(const char *) = dlsym(egl, "eglGetProcAddress");
    EGLBoolean (*p_eglTerminate)(EGLDisplay) = dlsym(egl, "eglTerminate");
    const unsigned char *(*p_glGetString)(unsigned int) = dlsym(gles, "glGetString");

    if (!p_eglGetDisplay || !p_eglInitialize || !p_eglQueryString || !p_eglBindAPI ||
        !p_eglCreateContext || !p_eglMakeCurrent || !p_eglGetProcAddress || !p_glGetString) {
        fprintf(stderr, "Missing core EGL/GLES symbols\n");
        return 1;
    }

    EGLDisplay dpy = p_eglGetDisplay(EGL_DEFAULT_DISPLAY);
    EGLint maj = 0, min = 0;
    if (dpy == EGL_NO_DISPLAY || !p_eglInitialize(dpy, &maj, &min)) {
        fprintf(stderr, "eglInitialize failed\n");
        return 1;
    }

    const char *egl_exts = p_eglQueryString(dpy, EGL_EXTENSIONS);
    printf("EGL=%d.%d vendor=%s\n", maj, min, p_eglQueryString(dpy, EGL_VENDOR));
    printf("EGL_EXTS_NEEDED: no_config=%d img_base=%d ahb=%d fence=%d\n",
           has_ext(egl_exts, "EGL_KHR_no_config_context"),
           has_ext(egl_exts, "EGL_KHR_image_base"),
           has_ext(egl_exts, "EGL_ANDROID_image_native_buffer"),
           has_ext(egl_exts, "EGL_ANDROID_native_fence_sync"));

    p_eglBindAPI(EGL_OPENGL_ES_API);
    EGLConfig cfg = NULL;
    EGLint ncfg = 0;
    if (!has_ext(egl_exts, "EGL_KHR_no_config_context") && p_eglChooseConfig) {
        const EGLint cfg_attrs[] = {EGL_RENDERABLE_TYPE, EGL_OPENGL_ES2_BIT, EGL_NONE};
        p_eglChooseConfig(dpy, cfg_attrs, &cfg, 1, &ncfg);
    }
    const EGLint ctx_attrs[] = {EGL_CONTEXT_CLIENT_VERSION, 2, EGL_NONE};
    EGLContext ctx = p_eglCreateContext(dpy, cfg, EGL_NO_CONTEXT, ctx_attrs);
    if (ctx == EGL_NO_CONTEXT || !p_eglMakeCurrent(dpy, EGL_NO_SURFACE, EGL_NO_SURFACE, ctx)) {
        fprintf(stderr, "eglCreateContext/MakeCurrent failed\n");
        p_eglTerminate(dpy);
        return 1;
    }

    const char *gl_exts = (const char *)p_glGetString(GL_EXTENSIONS);
    printf("GL=%s | %s\n", p_glGetString(GL_RENDERER), p_glGetString(GL_VERSION));
    printf("GL_EXTS_NEEDED: unpack=%d bgra_tex=%d bgra_read=%d egl_img=%d egl_ext=%d\n",
           has_ext(gl_exts, "GL_EXT_unpack_subimage"),
           has_ext(gl_exts, "GL_EXT_texture_format_BGRA8888"),
           has_ext(gl_exts, "GL_EXT_read_format_bgra"),
           has_ext(gl_exts, "GL_OES_EGL_image"),
           has_ext(gl_exts, "GL_OES_EGL_image_external"));
    printf("PROCS: eglGetNativeClientBufferANDROID=%d AHB_allocate=%d\n",
           p_eglGetProcAddress("eglGetNativeClientBufferANDROID") != NULL,
           android && dlsym(android, "AHardwareBuffer_allocate") != NULL);

    p_eglMakeCurrent(dpy, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
    p_eglTerminate(dpy);
    return 0;
}
