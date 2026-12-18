//go:build cgo

/* The guest of the tests, on Android. It has no Java of its own: what it
 * needs of the system it asks for by name. */
#include <android/api-level.h>
#include <android/looper.h>
#include <stdarg.h>
#include <stdlib.h>
#include <string.h>
#include <sys/eventfd.h>
#include <unistd.h>

#include "hands_android.h"
#include "testguest_android.h"

/* Everything must come on the thread that created the guest. */
static void here(tg_guest *g)
{
    if (!g->known)
        g->thread = pthread_self(), g->known = 1;
    else if (!pthread_equal(g->thread, pthread_self()))
        g->seen.strays++;
}

/* ---- Java, by name ---- */

static jmethodID method(JNIEnv *e, jobject o, const char *name, const char *sig)
{
    return (*e)->GetMethodID(e, (*e)->GetObjectClass(e, o), name, sig);
}

static jobject obj(JNIEnv *e, jobject o, const char *name, const char *sig, ...)
{
    jobject r;
    va_list ap;
    va_start(ap, sig);
    r = (*e)->CallObjectMethodV(e, o, method(e, o, name, sig), ap);
    va_end(ap);
    return r;
}

static void run(JNIEnv *e, jobject o, const char *name, const char *sig, ...)
{
    va_list ap;
    va_start(ap, sig);
    (*e)->CallVoidMethodV(e, o, method(e, o, name, sig), ap);
    va_end(ap);
}

static int is(JNIEnv *e, jobject o, const char *name, const char *sig, ...)
{
    jboolean r;
    va_list  ap;
    va_start(ap, sig);
    r = (*e)->CallBooleanMethodV(e, o, method(e, o, name, sig), ap);
    va_end(ap);
    return r != 0;
}

static jobject make(JNIEnv *e, const char *cls, const char *sig, ...)
{
    jclass  c = (*e)->FindClass(e, cls);
    jobject r;
    va_list ap;
    va_start(ap, sig);
    r = (*e)->NewObjectV(e, c, (*e)->GetMethodID(e, c, "<init>", sig), ap);
    va_end(ap);
    return r;
}

/* ---- the guest ---- */

static int32_t create(void *ctx, const quevu_site *site)
{
    tg_guest      *g = ctx;
    quevu_android *w = site->window;
    JNIEnv        *e = w->env;
    jobject        context, box, edit, button;

    here(g);
    g->seen.creates++;
    if (site->size < sizeof *site || w->size < sizeof *w || !site->emit || !site->leave)
        return -101;
    g->site = *site;
    g->window = w;
    site->emit(site->host, TG_CREATED, "created", 7);
    if (g->code)
        return g->code;
    context = obj(e, site->parent, "getContext", "()Landroid/content/Context;");
    box = make(e, "android/widget/LinearLayout", "(Landroid/content/Context;)V", context);
    edit = make(e, "android/widget/EditText", "(Landroid/content/Context;)V", context);
    button = make(e, "android/widget/Button", "(Landroid/content/Context;)V", context);
    run(e, box, "addView", "(Landroid/view/View;II)V", edit, (jint)400, (jint)-2);
    run(e, box, "addView", "(Landroid/view/View;)V", button);
    run(e, site->parent, "addView", "(Landroid/view/View;II)V", box, (jint)-1, (jint)-1);
    g->edit = (*e)->NewGlobalRef(e, edit);
    return 0;
}

static void resize(void *ctx, int32_t w, int32_t h)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.w = w, g->seen.h = h;
}

static void show(void *ctx, int32_t visible)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.visible = visible;
    g->seen.shows++;
}

static void focus(void *ctx, int32_t how)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.last_focus = how;
    g->seen.focuses++;
    is(g->window->env, g->edit, "requestFocus", "()Z");
}

static int32_t key(void *ctx, uint32_t k, uint32_t mods)
{
    tg_guest *g = ctx;
    (void)mods;
    here(g);
    g->seen.last_key = (int32_t)k;
    g->seen.keys++;
    return g->take_keys;
}

static void style(void *ctx, const quevu_site *site)
{
    tg_guest *g = ctx;
    (void)site;
    here(g);
    g->seen.styles++;
}

static void destroy(void *ctx)
{
    tg_guest *g = ctx;
    JNIEnv   *e = g->window->env;
    here(g);
    g->seen.destroys++;
    run(e, g->site.parent, "removeAllViews", "()V");
    (*e)->DeleteGlobalRef(e, g->edit);
    g->site.emit(g->site.host, TG_DESTROYED, NULL, 0);
}

/* ---- what it is told to do ---- */

static void over(tg_guest *g)
{
    quevu_android *w = g->window;
    uint32_t       n = g->held;
    if (w->hold()) /* this is no call */
        g->seen.strays++;
    g->held = 0;
    g->seen.waiting = 0;
    /* The first one may end the window, and then the test frees the guest. */
    w->release(n);
    w->release(n); /* once is enough; twice does no harm */
}

/* What the user or the system does while the call waits. Says how many things. */
static uint64_t meanwhile(tg_guest *g)
{
    uint64_t n = 0;
    if (g->press) {
        tg_hand h = {g->press, 0, 0, NULL};
        ((quevu_call)tg_press_fn())(&h, g->window);
        g->seen.pressed += h.done;
        free(g->press);
        g->press = NULL;
        n++;
    }
    if (g->remake) {
        g->remake = 0;
        run(g->window->env, g->window->activity, "recreate", "()V");
        n++;
    }
    return n;
}

/* Each thing asked for was one more in fd: what is left over ends the call. */
static int on_release(int fd, int events, void *data)
{
    uint64_t n;
    (void)events;
    if (read(fd, &n, sizeof n) == sizeof n && n > meanwhile(data))
        over(data);
    return 1;
}

static void answered(void *ctx, int32_t result, void *intent)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.answers++;
    g->seen.result = result;
    g->seen.chosen = intent && obj(g->window->env, intent, "getData", "()Landroid/net/Uri;");
    if (g->held)
        over(g);
}

static jobject intent(JNIEnv *e, const char *action)
{
    return make(e, "android/content/Intent", "(Ljava/lang/String;)V", (*e)->NewStringUTF(e, action));
}

static void night(quevu_android *w, jint mode)
{
    JNIEnv *e = w->env;
    jobject m = obj(e, w->activity, "getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;",
                    (*e)->NewStringUTF(e, "uimode"));
    run(e, m, "setApplicationNightMode", "(I)V", mode);
}

static void look(tg_guest *g)
{
    JNIEnv     *e = g->window->env;
    jstring     s = obj(e, obj(e, g->edit, "getText", "()Landroid/text/Editable;"), "toString", "()Ljava/lang/String;");
    const char *p = (*e)->GetStringUTFChars(e, s, NULL);
    jobject     root = obj(e, g->edit, "getRootView", "()Landroid/view/View;");
    jobject     top = obj(e, obj(e, g->window->activity, "getWindow", "()Landroid/view/Window;"), "getDecorView",
                          "()Landroid/view/View;");
    g->seen.typed = p && !strcmp(p, "typed");
    g->seen.in_place = (*e)->IsSameObject(e, root, top);
    g->seen.focused = is(e, g->edit, "isFocused", "()Z");
    (*e)->ReleaseStringUTFChars(e, s, p);
}

static void act(void *ctx, void *window)
{
    tg_guest      *g = ctx;
    quevu_android *w = window;
    JNIEnv        *e = w->env;
    jobject        pick;
    uint32_t       i;

    here(g);
    g->window = w;
    switch (g->what) {
    case TG_SEND:
        for (i = 0; i < TG_BURST; i++)
            g->site.emit(g->site.host, TG_NUMBER, &i, sizeof i);
        break;
    case TG_WAIT:
        if (g->fd < 0) {
            g->fd = eventfd(0, EFD_NONBLOCK);
            g->looper = ALooper_forThread();
            ALooper_addFd(g->looper, g->fd, ALOOPER_POLL_CALLBACK, ALOOPER_EVENT_INPUT, on_release, g);
        }
        g->held = w->hold();
        g->seen.waiting = g->held != 0;
        break;
    case TG_NOBODY:
        g->seen.opened = w->start(NULL, intent(e, "com.quevu.test.NOBODY"), answered, g);
        break;
    case TG_ASK:
        g->held = w->hold();
        g->seen.waiting = 1;
        pick = intent(e, "android.intent.action.OPEN_DOCUMENT");
        obj(e, pick, "setType", "(Ljava/lang/String;)Landroid/content/Intent;", (*e)->NewStringUTF(e, "*/*"));
        g->seen.opened = w->start(NULL, pick, answered, g);
        break;
    case TG_TYPE:
        run(e, g->edit, "setText", "(Ljava/lang/CharSequence;)V", (*e)->NewStringUTF(e, "typed"));
        break;
    case TG_LOOK:
        look(g);
        break;
    case TG_REMAKE:
        run(e, w->activity, "recreate", "()V");
        break;
    case TG_BACK:
        run(e, w->activity, "onBackPressed", "()V");
        break;
    case TG_LANDSCAPE:
    case TG_PORTRAIT:
        run(e, w->activity, "setRequestedOrientation", "(I)V", (jint)(g->what == TG_PORTRAIT));
        break;
    case TG_NIGHT:
        night(w, 2);
        break;
    case TG_DAY:
        night(w, 1);
        break;
    default:
        break;
    }
    if (w->env == e && w->app)
        g->seen.calls++;
}

tg_guest *tg_new(int32_t code)
{
    tg_guest *g = calloc(1, sizeof *g);
    g->code = code;
    g->fd = -1;
    g->table.size = sizeof g->table;
    g->table.ctx = g;
    g->table.create = create;
    g->table.resize = resize;
    g->table.show = show;
    g->table.focus = focus;
    g->table.key = key;
    g->table.style = style;
    g->table.destroy = destroy;
    return g;
}

quevu_guest *tg_table(tg_guest *g)
{
    return &g->table;
}

void *tg_do_fn(void)
{
    return (void *)act;
}

/* From a test: the thread of the window does it, from its loop. */
void tg_release(tg_guest *g)
{
    static const uint64_t one = 1;
    if (write(g->fd, &one, sizeof one) < 0)
        g->seen.strays++;
}

void tg_press_now(tg_guest *g, const char *text)
{
    g->press = strdup(text);
    tg_release(g);
}

void tg_remake_now(tg_guest *g)
{
    g->remake = 1;
    tg_release(g);
}

void tg_take_keys(tg_guest *g, int32_t on)
{
    g->take_keys = on;
}

tg_seen tg_read(tg_guest *g)
{
    return g->seen;
}

void tg_free(tg_guest *g)
{
    if (g->fd >= 0) {
        ALooper_removeFd(g->looper, g->fd);
        close(g->fd);
    }
    free(g);
}

int tg_api(void)
{
    return android_get_device_api_level();
}
