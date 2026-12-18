//go:build cgo

/* Eyes and hands for the tests: they go through the views of every window
 * of the program, menus and dialogs included. */
#include <android/api-level.h>
#include <jni.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "../../quevu_guest.h"
#include "hands_android.h"

typedef struct walk {
    JNIEnv     *e;
    const char *want; /* look for this...     */
    jclass      kind; /* ...or for one of these... */
    char       *out;  /* ...or write them all */
    size_t      n, cap;
    int         off; /* inside of something disabled */
    jobject     found;
} walk;

static jclass cls(JNIEnv *e, const char *name)
{
    return (*e)->FindClass(e, name);
}

static int a(JNIEnv *e, jobject o, const char *name)
{
    return (*e)->IsInstanceOf(e, o, cls(e, name));
}

static jmethodID method(JNIEnv *e, jobject o, const char *name, const char *sig)
{
    return (*e)->GetMethodID(e, (*e)->GetObjectClass(e, o), name, sig);
}

static jobject obj(JNIEnv *e, jobject o, const char *name, const char *sig, ...)
{
    va_list ap;
    jobject r;
    va_start(ap, sig);
    r = (*e)->CallObjectMethodV(e, o, method(e, o, name, sig), ap);
    va_end(ap);
    return r;
}

static jint num(JNIEnv *e, jobject o, const char *name, const char *sig, ...)
{
    va_list ap;
    jint    r;
    va_start(ap, sig);
    r = (*e)->CallIntMethodV(e, o, method(e, o, name, sig), ap);
    va_end(ap);
    return r;
}

static int is(JNIEnv *e, jobject o, const char *name, const char *sig, ...)
{
    va_list  ap;
    jboolean r;
    va_start(ap, sig);
    r = (*e)->CallBooleanMethodV(e, o, method(e, o, name, sig), ap);
    va_end(ap);
    return r != 0;
}

static void put(walk *w, const char *s)
{
    size_t n = strlen(s);
    if (w->n + n + 1 > w->cap) {
        w->cap = (w->n + n + 1) * 2;
        w->out = realloc(w->out, w->cap);
    }
    memcpy(w->out + w->n, s, n + 1);
    w->n += n;
}

/* What a view says: its text or, if it is a drawing, what it is called. */
static char *words(JNIEnv *e, jobject v)
{
    jobject     s = a(e, v, "android/widget/TextView") ? obj(e, v, "getText", "()Ljava/lang/CharSequence;") : NULL;
    const char *p;
    char       *copy;
    if (!s && a(e, v, "android/widget/ImageView"))
        s = obj(e, v, "getContentDescription", "()Ljava/lang/CharSequence;");
    if (!s)
        return NULL;
    s = obj(e, s, "toString", "()Ljava/lang/String;");
    p = (*e)->GetStringUTFChars(e, s, NULL);
    copy = strdup(p);
    (*e)->ReleaseStringUTFChars(e, s, p);
    return copy;
}

/*
 * Whether a view is selected only because the row of a list it is in is:
 * without a finger, a list keeps one row selected, and its parts with it.
 */
static int row_selected(JNIEnv *e, jobject v)
{
    jobject p = obj(e, v, "getParent", "()Landroid/view/ViewParent;");
    return p && a(e, p, "android/view/View") && is(e, p, "isSelected", "()Z");
}

static void write_view(walk *w, jobject v)
{
    JNIEnv *e = w->e;
    char   *s = words(e, v), ground[16];
    jobject back;
    int     box = a(e, v, "android/widget/CompoundButton");

    if ((!s || !*s) && !box) {
        free(s);
        return;
    }
    if (s)
        put(w, s);
    free(s);
    if (box)
        put(w, is(e, v, "isChecked", "()Z") ? "[x]" : "[ ]");
    if (w->off || !is(e, v, "isEnabled", "()Z"))
        put(w, " [off]");
    if (a(e, v, "android/widget/Button") && is(e, v, "isSelected", "()Z") && !row_selected(e, v))
        put(w, " [sel]");
    back = obj(e, v, "getBackground", "()Landroid/graphics/drawable/Drawable;");
    if (back && a(e, back, "android/graphics/drawable/ColorDrawable")) {
        jint rgb = num(e, back, "getColor", "()I");
        if (rgb) {
            snprintf(ground, sizeof ground, " {%06x}", rgb & 0xffffff);
            put(w, ground);
        }
    }
    put(w, "\n");
}

/* Goes through what is in sight. Stops when it finds what it looks for. */
static void go(walk *w, jobject v)
{
    JNIEnv *e = w->e;
    jint    i, n;
    int     off = w->off;

    if (w->found || num(e, v, "getVisibility", "()I") != 0)
        return;
    if (w->want) {
        char *s = words(e, v);
        if (s && !strcmp(s, w->want))
            w->found = (*e)->NewGlobalRef(e, v);
        free(s);
    } else if (w->kind) {
        if ((*e)->IsInstanceOf(e, v, w->kind))
            w->found = (*e)->NewGlobalRef(e, v);
    } else {
        write_view(w, v);
    }
    if (!a(e, v, "android/view/ViewGroup"))
        return;
    w->off = off || !is(e, v, "isEnabled", "()Z");
    n = num(e, v, "getChildCount", "()I");
    for (i = 0; i < n && !w->found; i++) {
        (*e)->PushLocalFrame(e, 32);
        go(w, obj(e, v, "getChildAt", "(I)Landroid/view/View;", i));
        (*e)->PopLocalFrame(e, NULL);
    }
    w->off = off;
}

/* The windows of the program, the last one on top. */
static jobject windows(JNIEnv *e)
{
    jclass c;
    if (android_get_device_api_level() >= 29) {
        c = cls(e, "android/view/inspector/WindowInspector");
        return (*e)->CallStaticObjectMethod(e, c,
                                            (*e)->GetStaticMethodID(e, c, "getGlobalWindowViews", "()Ljava/util/List;"));
    }
    c = cls(e, "android/view/WindowManagerGlobal");
    return (*e)->GetObjectField(
        e,
        (*e)->CallStaticObjectMethod(
            e, c, (*e)->GetStaticMethodID(e, c, "getInstance", "()Landroid/view/WindowManagerGlobal;")),
        (*e)->GetFieldID(e, c, "mViews", "Ljava/util/ArrayList;"));
}

static void everywhere(walk *w)
{
    JNIEnv *e = w->e;
    jobject all = windows(e);
    jint    i;
    for (i = num(e, all, "size", "()I") - 1; i >= 0 && !w->found; i--) {
        (*e)->PushLocalFrame(e, 32);
        go(w, obj(e, all, "get", "(I)Ljava/lang/Object;", i));
        (*e)->PopLocalFrame(e, NULL);
    }
}

static void screen(void *ctx, void *window)
{
    tg_hand *h = ctx;
    walk     w = {((quevu_android *)window)->env};
    put(&w, "");
    everywhere(&w);
    h->seen = w.out;
    h->done = 1;
}

/* An entry of a list is pressed through the list, if it can be. */
static int press_item(JNIEnv *e, jobject list, jobject item)
{
    jint    pos = num(e, list, "getPositionForView", "(Landroid/view/View;)I", item);
    jobject adapter = obj(e, list, "getAdapter", "()Landroid/widget/Adapter;");
    if (!is(e, item, "isEnabled", "()Z") ||
        (a(e, adapter, "android/widget/ListAdapter") && !is(e, adapter, "isEnabled", "(I)Z", pos)))
        return 0;
    is(e, list, "performItemClick", "(Landroid/view/View;IJ)Z", item, pos, (jlong)pos);
    return 1;
}

static void press(void *ctx, void *window)
{
    tg_hand *h = ctx;
    walk     w = {((quevu_android *)window)->env, h->text};
    JNIEnv  *e = w.e;
    jobject  v;

    everywhere(&w);
    for (v = w.found; v && a(e, v, "android/view/View");) {
        jobject up = obj(e, v, "getParent", "()Landroid/view/ViewParent;");
        if (up && a(e, up, "android/widget/AdapterView")) {
            h->done = press_item(e, up, v);
            break;
        }
        if (is(e, v, "isClickable", "()Z")) {
            if (is(e, v, "isEnabled", "()Z"))
                h->done = is(e, v, "performClick", "()Z");
            break;
        }
        v = up;
    }
    if (w.found)
        (*e)->DeleteGlobalRef(e, w.found);
}

static jobject first(JNIEnv *e, const char *kind)
{
    walk    w = {e};
    jobject v;
    w.kind = cls(e, kind);
    everywhere(&w);
    if (!w.found)
        return NULL;
    v = (*e)->NewLocalRef(e, w.found);
    (*e)->DeleteGlobalRef(e, w.found);
    return v;
}

static void write_box(void *ctx, void *window)
{
    tg_hand *h = ctx;
    JNIEnv  *e = ((quevu_android *)window)->env;
    jobject  v = first(e, "android/widget/EditText");
    if (!v)
        return;
    (*e)->CallVoidMethod(e, v, method(e, v, "setText", "(Ljava/lang/CharSequence;)V"), (*e)->NewStringUTF(e, h->text));
    h->done = 1;
}

static void enter(void *ctx, void *window)
{
    tg_hand *h = ctx;
    JNIEnv  *e = ((quevu_android *)window)->env;
    jobject  v = first(e, "android/widget/EditText");
    if (!v)
        return;
    (*e)->CallVoidMethod(e, v, method(e, v, "onEditorAction", "(I)V"), (jint)3); /* IME_ACTION_SEARCH */
    h->done = 1;
}

/* The lines of the console in front; a menu has a list too. */
#define LINES "com/quevu/Console$Page"

/* The line number so many of the ones in sight, and its list. */
static jobject line(JNIEnv *e, int n, jobject *list)
{
    *list = first(e, LINES);
    return *list ? obj(e, *list, "getChildAt", "(I)Landroid/view/View;", (jint)n) : NULL;
}

static void on_line(tg_hand *h, JNIEnv *e, int longer)
{
    jobject list, v = line(e, h->number, &list);
    jint    pos;
    jlong   id;
    if (!v)
        return;
    pos = num(e, list, "getPositionForView", "(Landroid/view/View;)I", v);
    id = (*e)->CallLongMethod(e, list, method(e, list, "getItemIdAtPosition", "(I)J"), pos);
    if (longer) {
        jobject l = obj(e, list, "getOnItemLongClickListener",
                        "()Landroid/widget/AdapterView$OnItemLongClickListener;");
        h->done = is(e, l, "onItemLongClick", "(Landroid/widget/AdapterView;Landroid/view/View;IJ)Z", list, v, pos, id);
    } else {
        h->done = is(e, list, "performItemClick", "(Landroid/view/View;IJ)Z", v, pos, id);
    }
}

static void pick(void *ctx, void *window)
{
    on_line(ctx, ((quevu_android *)window)->env, 1);
}

static void tap(void *ctx, void *window)
{
    on_line(ctx, ((quevu_android *)window)->env, 0);
}

static void touch(JNIEnv *e, jobject activity, jlong down, jlong now, jint action, jfloat x, jfloat y)
{
    jclass  c = cls(e, "android/view/MotionEvent");
    jobject ev = (*e)->CallStaticObjectMethod(
        e, c, (*e)->GetStaticMethodID(e, c, "obtain", "(JJIFFI)Landroid/view/MotionEvent;"), down, now, action, x, y,
        (jint)0);
    is(e, activity, "dispatchTouchEvent", "(Landroid/view/MotionEvent;)Z", ev);
}

/* Where something is in its window: left, top, width and height. */
static void where(JNIEnv *e, jobject v, jint at[4])
{
    jintArray p = (*e)->NewIntArray(e, 2);
    (*e)->CallVoidMethod(e, v, method(e, v, "getLocationInWindow", "([I)V"), p);
    (*e)->GetIntArrayRegion(e, p, 0, 2, at);
    at[2] = num(e, v, "getWidth", "()I");
    at[3] = num(e, v, "getHeight", "()I");
}

static jlong now(JNIEnv *e)
{
    jclass c = cls(e, "android/os/SystemClock");
    return (*e)->CallStaticLongMethod(e, c, (*e)->GetStaticMethodID(e, c, "uptimeMillis", "()J"));
}

static void find_where(void *ctx, void *window)
{
    tg_hand *h = ctx;
    walk     w = {((quevu_android *)window)->env, h->text};
    jint     at[4];
    char     s[64];

    everywhere(&w);
    if (!w.found)
        return;
    where(w.e, w.found, at);
    (*w.e)->DeleteGlobalRef(w.e, w.found);
    snprintf(s, sizeof s, "%d %d %d %d", at[0], at[1], at[2], at[3]);
    h->seen = strdup(s);
    h->done = 1;
}

/* Where the finger is, and since when. */
static jfloat finger_x, finger_y;
static jlong  finger_down;

static void down(void *ctx, void *window)
{
    tg_hand *h = ctx;
    walk     w = {((quevu_android *)window)->env, h->text};
    jint     at[4];

    everywhere(&w);
    if (!w.found)
        return;
    where(w.e, w.found, at);
    (*w.e)->DeleteGlobalRef(w.e, w.found);
    finger_x = (jfloat)at[0] + (jfloat)at[2] / 2;
    finger_y = (jfloat)at[1] + (jfloat)at[3] / 2;
    finger_down = now(w.e);
    touch(w.e, ((quevu_android *)window)->activity, finger_down, finger_down, 0, finger_x, finger_y);
    h->done = 1;
}

static void finger_up(void *ctx, void *window)
{
    JNIEnv *e = ((quevu_android *)window)->env;
    touch(e, ((quevu_android *)window)->activity, finger_down, now(e), 1, finger_x, finger_y);
    ((tg_hand *)ctx)->done = 1;
}

/* A finger that goes down on the lines, moves and, after a while, goes up. */
static void drag(void *ctx, void *window)
{
    tg_hand *h = ctx;
    JNIEnv  *e = ((quevu_android *)window)->env;
    jobject  activity = ((quevu_android *)window)->activity, list = first(e, LINES);
    jlong    t = now(e);
    jint     at[4];
    float    x, y, far = (float)h->number;
    int      i;

    if (!list)
        return;
    where(e, list, at);
    /* The finger stays on the list. */
    if (far > (float)at[3] * 0.9f)
        far = (float)at[3] * 0.9f;
    if (far < (float)at[3] * -0.9f)
        far = (float)at[3] * -0.9f;
    x = (float)at[0] + (float)at[2] / 2;
    y = (float)at[1] + (float)at[3] / 2 - far / 2;
    touch(e, activity, t, t, 0, x, y);
    for (i = 1; i <= 10; i++)
        touch(e, activity, t, t + i * 16, 2, x, y + far * (float)i / 10);
    touch(e, activity, t, t + 500, 2, x, y + far);
    touch(e, activity, t, t + 510, 1, x, y + far);
    h->done = 1;
}

static void clip(void *ctx, void *window)
{
    tg_hand    *h = ctx;
    JNIEnv     *e = ((quevu_android *)window)->env;
    jobject     activity = ((quevu_android *)window)->activity;
    jobject     m = obj(e, activity, "getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;",
                        (*e)->NewStringUTF(e, "clipboard"));
    jobject     c = obj(e, m, "getPrimaryClip", "()Landroid/content/ClipData;");
    jobject     s;
    const char *p;
    if (!c)
        return;
    s = obj(e, obj(e, c, "getItemAt", "(I)Landroid/content/ClipData$Item;", (jint)0), "getText",
            "()Ljava/lang/CharSequence;");
    s = obj(e, s, "toString", "()Ljava/lang/String;");
    p = (*e)->GetStringUTFChars(e, s, NULL);
    h->seen = strdup(p);
    h->done = 1;
    (*e)->ReleaseStringUTFChars(e, s, p);
}

/* A word of the system, in the language of the device: "ok", "cancel"... */
static void word(void *ctx, void *window)
{
    tg_hand    *h = ctx;
    JNIEnv     *e = ((quevu_android *)window)->env;
    jobject     r = obj(e, ((quevu_android *)window)->activity, "getResources", "()Landroid/content/res/Resources;");
    jint        id = num(e, r, "getIdentifier", "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)I",
                         (*e)->NewStringUTF(e, h->text), (*e)->NewStringUTF(e, "string"),
                         (*e)->NewStringUTF(e, "android"));
    jobject     s;
    const char *p;
    if (!id)
        return;
    s = obj(e, r, "getString", "(I)Ljava/lang/String;", id);
    p = (*e)->GetStringUTFChars(e, s, NULL);
    h->seen = strdup(p);
    h->done = 1;
    (*e)->ReleaseStringUTFChars(e, s, p);
}

static void day(void *ctx, void *window)
{
    tg_hand *h = ctx;
    JNIEnv  *e = ((quevu_android *)window)->env;
    jobject  v = first(e, "android/widget/DatePicker");
    if (!v)
        return;
    (*e)->CallVoidMethod(e, v, method(e, v, "updateDate", "(III)V"), (jint)(h->number / 10000),
                         (jint)(h->number / 100 % 100 - 1), (jint)(h->number % 100));
    h->done = 1;
}

static void hour(void *ctx, void *window)
{
    tg_hand *h = ctx;
    JNIEnv  *e = ((quevu_android *)window)->env;
    jobject  v = first(e, "android/widget/TimePicker");
    if (!v)
        return;
    (*e)->CallVoidMethod(e, v, method(e, v, "setHour", "(I)V"), (jint)(h->number / 100));
    (*e)->CallVoidMethod(e, v, method(e, v, "setMinute", "(I)V"), (jint)(h->number % 100));
    h->done = 1;
}

void *tg_screen_fn(void) { return (void *)screen; }
void *tg_press_fn(void) { return (void *)press; }
void *tg_word_fn(void) { return (void *)word; }
void *tg_write_fn(void) { return (void *)write_box; }
void *tg_pick_fn(void) { return (void *)pick; }
void *tg_tap_fn(void) { return (void *)tap; }
void *tg_drag_fn(void) { return (void *)drag; }
void *tg_clip_fn(void) { return (void *)clip; }
void *tg_enter_fn(void) { return (void *)enter; }
void *tg_down_fn(void) { return (void *)down; }
void *tg_up_fn(void) { return (void *)finger_up; }
void *tg_where_fn(void) { return (void *)find_where; }
void *tg_day_fn(void) { return (void *)day; }
void *tg_hour_fn(void) { return (void *)hour; }
