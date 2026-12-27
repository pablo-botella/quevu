//go:build cgo

/*
 * qv_host_android.c - the tabs lent to guests and the calls of the host, on
 * Android. See quevu_guest.h.
 *
 * A guest lives in a place of its own, a FrameLayout that is kept by Core
 * and taken in by every new screen: the guest does not notice.
 *
 * As in the other windows, creating a guest and running a call are jobs:
 * they wait their turn and run one at a time, never in the middle of a
 * command. What is different is that a job cannot run a message loop. One
 * that has to wait says so with hold, returns, and is over with release.
 */
#include <stdlib.h>
#include <string.h>

#include "qv_android.h"

typedef struct host {
    struct host *next;
    uint32_t     id; /* of its tab */
    quevu_guest  g;
    quevu_site   site;
    int          alive;  /* created, and not destroyed yet */
    int          ending; /* it opens nothing more          */
    int          failed, code;
    int          width, height; /* what its place measures */
    int          told_w, told_h, visible;
} host;

typedef struct job {
    struct job *next;
    uint32_t    id;
    uint32_t    tab; /* the host tab it belongs to; 0: none */
    quevu_call  fn;  /* null: create the guest of the tab   */
    void       *ctx;
} job;

/* A screen of somebody else that is open, and who waits for its answer. */
typedef struct asked {
    struct asked *next;
    jint          id;
    const host   *from; /* null: a call with no tab */
    quevu_answer  answer;
    void         *ctx;
} asked;

static jmethodID j_host_add, j_later, j_leave, j_open_other, j_close_other, j_tab_select;

static quevu_android android; /* what a guest gets as the window */

static host    *hosts;
static uint32_t front;      /* the tab in front                           */
static uint32_t front_wait; /* asked to the front before its guest was in */

static job     *jobs, *running;
static int      inside;     /* the function of the one running has not returned */
static uint32_t held;       /* the number of the one running, if it said hold   */
static int      tab_closes; /* its tab goes when it ends                        */
static int      quits;      /* as the window does                               */
static int      closing;    /* the window is going: nothing more is opened      */

static asked *answers;

static host *find(uint32_t id)
{
    host *g;
    for (g = hosts; g && g->id != id; g = g->next)
        ;
    return g;
}

/* The guest of a tab, if it is there. */
static host *guest(uint32_t id)
{
    host *g = find(id);
    return g && g->alive ? g : NULL;
}

/* ---- what a guest may ask for ---- */

static void on_leave(void *p, int32_t backward)
{
    (void)backward; /* the row of tabs is both before and after the page */
    (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_leave, (jint)((host *)p)->id);
    qv_java_check("quevu: leave");
}

static void on_emit(void *p, uint32_t op, const void *data, uint32_t len)
{
    qv_emit_guest(((host *)p)->id, op, data, len);
}

static int32_t on_start(void *from, void *intent, quevu_answer answer, void *ctx)
{
    static jint last;
    const host *g = from;
    asked      *a;
    int         open = 0;

    last = last < 0xffff ? last + 1 : 1;
    if (intent && !quits && !closing && !(g && g->ending)) {
        open = (*qv_env)->CallStaticBooleanMethod(qv_env, qv_core, j_open_other, (jobject)intent, last);
        qv_java_check("quevu: a screen of somebody else");
    }
    if (!open) {
        answer(ctx, 0, NULL);
        return 0;
    }
    a = qv_alloc(sizeof *a);
    a->id = last;
    a->from = g;
    a->answer = answer;
    a->ctx = ctx;
    a->next = answers;
    answers = a;
    return 1;
}

static void give(asked **at, jint result, jobject intent)
{
    asked *a = *at;
    *at = a->next;
    a->answer(a->ctx, result, intent);
    free(a);
    qv_java_check("quevu: a guest, with an answer");
}

/* What a guest opened is closed, and it hears so; with null, what anybody did. */
static void give_up(const host *from)
{
    asked **at = &answers;
    while (*at) {
        if (from && (*at)->from != from) {
            at = &(*at)->next;
            continue;
        }
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_close_other, (*at)->id);
        qv_java_check("quevu: a screen that is not needed any more");
        give(at, 0, NULL);
        at = &answers; /* the list may be another by now */
    }
}

static uint32_t on_hold(void)
{
    if (!inside)
        return 0;
    held = running->id;
    return held;
}

static void job_over(int ran);

static void on_release(uint32_t call)
{
    if (!call || call != held)
        return;
    held = 0;
    if (!inside)
        job_over(1);
}

/* ---- guests ---- */

/* Tells a guest how much place it has, if that changed. */
static void tell_size(host *g)
{
    if (!g->alive || !g->width || !g->height || (g->width == g->told_w && g->height == g->told_h))
        return;
    g->told_w = g->width;
    g->told_h = g->height;
    if (g->g.resize)
        g->g.resize(g->g.ctx, g->width, g->height);
    qv_java_check("quevu: a guest, in resize");
}

/* The tab the host was last told is in front. */
static uint32_t front_told;

/* Every guest knows whether its tab is the one in front. */
static void tell_front(void)
{
    host *g;
    for (g = hosts; g; g = g->next) {
        int visible = g->id == front;
        if (!g->alive || g->visible == visible)
            continue;
        g->visible = visible;
        if (g->g.show)
            g->g.show(g->g.ctx, visible);
        qv_java_check("quevu: a guest, in show");
    }
}

static void give_keyboard(void)
{
    host *g = guest(front);
    if (g && g->g.focus)
        g->g.focus(g->g.ctx, QUEVU_FOCUS_DIRECT);
    qv_java_check("quevu: a guest, in focus");
}

/* Brings a tab to the front, as when it is chosen. */
static void to_front(uint32_t id)
{
    (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_tab_select, (jint)id);
    qv_java_check("quevu: a tab to the front");
}

/* The last thing a guest hears. Its views are still there. */
static void end_guest(host *g)
{
    if (!g->alive)
        return;
    g->ending = 1;
    give_up(g);
    g->alive = 0;
    if (g->g.destroy)
        g->g.destroy(g->g.ctx);
    qv_java_check("quevu: a guest, in destroy");
}

static void emit_end(const host *g)
{
    qv_emit(QUEVU_EV_HOST_END, g->id, g->failed != 0, (uint32_t)g->code, 0);
}

static void create_guest(host *g)
{
    g->site.size = sizeof g->site;
    g->site.window = &android;
    g->site.host = g;
    g->site.leave = on_leave;
    g->site.emit = on_emit;
    g->code = g->g.create ? g->g.create(g->g.ctx, &g->site) : 0;
    qv_java_check("quevu: a guest, in create");
    g->failed = g->code != 0;
    g->alive = !g->failed;
    if (g->failed) {
        g->ending = 1;
        give_up(g);
        tab_closes = 1;
    }
}

/* ---- jobs ---- */

static void add_job(uint32_t id, uint32_t tab, quevu_call fn, void *ctx)
{
    job *j = qv_alloc(sizeof *j), **last = &jobs;
    j->id = id;
    j->tab = tab;
    j->fn = fn;
    j->ctx = ctx;
    while (*last)
        last = &(*last)->next;
    *last = j;
}

/* The job that was running is over: what it held back is done now. */
static void job_over(int ran)
{
    uint32_t tab = running->tab;
    host    *g = running->fn ? NULL : guest(tab);

    if (running->fn)
        qv_emit(QUEVU_EV_CALL_END, running->id, (uint32_t)ran, 0, 0);
    free(running);
    running = NULL;
    if (quits) {
        quits = 0;
        qv_window_over();
        return;
    }
    if (tab_closes) {
        tab_closes = 0;
        qv_tab_remove(tab);
    } else if (g) {
        /* The guest is in: it learns where it stands. */
        tell_size(g);
        tell_front();
        if (front == tab)
            give_keyboard();
    }
    qv_host_jobs();
}

static void run_job(void)
{
    host *g;
    int   ran = 0;

    if (running || !jobs)
        return;
    running = jobs;
    jobs = running->next;
    held = 0;
    g = find(running->tab);
    if (!running->fn) {
        if (g) {
            if (front_wait == g->id) {
                /* Asked to the front while it waited: its turn has come. */
                front_wait = 0;
                to_front(g->id);
            }
            create_guest(g);
        }
    } else if (!running->tab || (g && g->alive)) {
        ran = inside = 1;
        running->fn(running->ctx, &android);
        inside = 0;
        qv_java_check("quevu: a call");
        if (held)
            return; /* it goes on: release ends it */
    }
    job_over(ran);
}

/* ---- for the window ---- */

void qv_host_add(const qv_cmd *c)
{
    host   *g = qv_alloc(sizeof *g);
    jobject place;

    g->id = c->id;
    g->g = c->guest;
    g->visible = -1;
    g->next = hosts;
    hosts = g;
    place = (*qv_env)->CallStaticObjectMethod(qv_env, qv_core, j_host_add, (jint)c->id, qv_java_text(c->text),
                                              (jint)c->weight);
    qv_java_check("quevu: a place for a guest");
    g->site.parent = (*qv_env)->NewGlobalRef(qv_env, place);
    add_job(0, c->id, NULL, NULL);
}

void qv_host_call(const qv_cmd *c)
{
    add_job(c->id, c->tab, c->fn, c->ctx);
}

/*
 * A tab is asked to the front. One whose guest still waits for its turn to
 * be created, maybe behind a call that holds, would show an empty page: it
 * does not come now but when that turn does, unless another tab is asked
 * for, or chosen, in the meantime.
 */
void qv_host_select(uint32_t id)
{
    const host *g = find(id);
    if (g && !g->alive && !g->failed) {
        front_wait = id;
        return;
    }
    to_front(id);
    /* If there is such a tab it is in front now: no other is waited for. */
    if (front == id)
        front_wait = 0;
}

int qv_host_leaves(uint32_t id)
{
    host *g = find(id);
    if (!g)
        return 1;
    if (running && running->tab == id) {
        tab_closes = 1;
        return 0;
    }
    end_guest(g);
    return 1;
}

static void drop(host **at)
{
    host *g = *at;
    *at = g->next;
    emit_end(g);
    (*qv_env)->DeleteGlobalRef(qv_env, g->site.parent);
    free(g);
}

void qv_host_left(uint32_t id)
{
    host **at;
    if (front_wait == id)
        front_wait = 0;
    for (at = &hosts; *at; at = &(*at)->next) {
        if ((*at)->id == id) {
            drop(at);
            return;
        }
    }
}

/*
 * They run from a message of their own: whoever asked has finished by then,
 * and the screen has had time to make room.
 */
void qv_host_jobs(void)
{
    if (!jobs || running)
        return;
    (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_later);
    qv_java_check("quevu: later");
}

int qv_host_quit(void)
{
    host *g;
    if (running) {
        quits = 1;
        /* If it waits for somebody, it waits no more. */
        give_up(NULL);
        return 0;
    }
    closing = 1;
    for (g = hosts; g; g = g->next)
        end_guest(g);
    give_up(NULL);
    return 1;
}

void qv_host_over(void)
{
    while (hosts)
        drop(&hosts);
    /* The calls that were waiting do not run any more. */
    while (jobs) {
        job *next = jobs->next;
        free(jobs);
        jobs = next;
    }
    front = 0;
    front_told = 0;
    front_wait = 0;
    closing = 0;
    tab_closes = 0;
}

/* ---- called from Java ---- */

static void n_jobs(JNIEnv *e, jclass cls)
{
    (void)e, (void)cls;
    run_job();
}

static void n_front(JNIEnv *e, jclass cls, jint tab, jboolean chosen)
{
    (void)e, (void)cls;
    /* Another tab was chosen: one that waited for its guest does not come. */
    if (chosen && (uint32_t)tab != front)
        front_wait = 0;
    front = (uint32_t)tab;
    /* The host hears of every change of the tab in front, once. */
    if (front != front_told) {
        front_told = front;
        qv_emit(QUEVU_EV_TAB_FRONT, front, 0, 0, 0);
    }
    tell_front();
    if (chosen)
        give_keyboard();
}

static void n_placed(JNIEnv *e, jclass cls, jint tab, jint width, jint height)
{
    host *g = find((uint32_t)tab);
    (void)e, (void)cls;
    if (!g)
        return;
    g->width = width;
    g->height = height;
    tell_size(g);
}

static void n_style(JNIEnv *e, jclass cls, jint tab)
{
    host *g = guest((uint32_t)tab);
    (void)e, (void)cls;
    if (g && g->g.style)
        g->g.style(g->g.ctx, &g->site);
    qv_java_check("quevu: a guest, in style");
}

/* Offers a key to the guest in front. Says whether it was used. */
static jboolean n_key(JNIEnv *e, jclass cls, jint key, jint mods)
{
    host    *g = guest(front);
    jboolean used;
    (void)e, (void)cls;
    used = g && g->g.key && g->g.key(g->g.ctx, (uint32_t)key, (uint32_t)mods);
    qv_java_check("quevu: a guest, in key");
    return used;
}

static void n_answer(JNIEnv *e, jclass cls, jint id, jint result, jobject intent)
{
    asked **at;
    (void)e, (void)cls;
    for (at = &answers; *at; at = &(*at)->next) {
        if ((*at)->id == id) {
            give(at, result, intent);
            return;
        }
    }
}

/* The task of the program is gone, and with it whatever was open. */
static void n_abandoned(JNIEnv *e, jclass cls)
{
    (void)e, (void)cls;
    give_up(NULL);
}

/* Back, with nothing to go back to. Says whether there is a window to ask. */
static jboolean n_back(JNIEnv *e, jclass cls)
{
    (void)e, (void)cls;
    if (qv_window_up())
        qv_emit(QUEVU_EV_CLOSE, 0, 0, 0, 0);
    return qv_window_up() != 0;
}

/* The Activity of the moment, or null. */
static void n_activity(JNIEnv *e, jclass cls, jobject activity)
{
    (void)cls;
    if (android.activity)
        (*e)->DeleteGlobalRef(e, android.activity);
    android.activity = activity ? (*e)->NewGlobalRef(e, activity) : NULL;
}

int qv_host_load(JNIEnv *env, jclass core)
{
    static const JNINativeMethod methods[] = {
        {"jobs", "()V", (void *)n_jobs},
        {"inFront", "(IZ)V", (void *)n_front},
        {"placed", "(III)V", (void *)n_placed},
        {"style", "(I)V", (void *)n_style},
        {"key", "(II)Z", (void *)n_key},
        {"answer", "(IILandroid/content/Intent;)V", (void *)n_answer},
        {"activity", "(Landroid/app/Activity;)V", (void *)n_activity},
        {"abandoned", "()V", (void *)n_abandoned},
        {"back", "()Z", (void *)n_back},
    };
    return (*env)->RegisterNatives(env, core, methods, sizeof methods / sizeof *methods) == JNI_OK;
}

static JavaVM *java;

void *quevu_android_java(void **app)
{
    if (app)
        *app = android.app;
    return java;
}

void qv_host_start(jobject app)
{
    j_host_add = qv_java_method("hostAdd", "(ILjava/lang/String;I)Landroid/view/ViewGroup;");
    j_later = qv_java_method("later", "()V");
    j_leave = qv_java_method("leave", "(I)V");
    j_open_other = qv_java_method("openOther", "(Landroid/content/Intent;I)Z");
    j_close_other = qv_java_method("closeOther", "(I)V");
    j_tab_select = qv_java_method("tabSelect", "(I)V");
    android.size = sizeof android;
    android.env = qv_env;
    android.app = (*qv_env)->NewGlobalRef(qv_env, app);
    (*qv_env)->GetJavaVM(qv_env, &java);
    android.start = on_start;
    android.hold = on_hold;
    android.release = on_release;
}
