//go:build cgo

/*
 * qv_win_android.c - the window, on Android.
 *
 * The window is a screen of the application (an Activity), drawn with
 * the controls of the system by the few classes of android/java. The tabs
 * it lends to others are in qv_host_android.c.
 * Everything here runs on the main thread of the process, the only one
 * that may touch a control, except where it says otherwise.
 *
 * A screen comes and goes: Android destroys it and makes another when the
 * phone is turned, or when it is short of memory. The window does not go
 * with it. What it holds lives here and in the static part of the Java
 * side, and each new screen is filled from there.
 */
#include <android/log.h>
#include <android/looper.h>
#include <errno.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "qv_android.h"

#define TAG "quevu"

/* Lines a console holds, and how many it asks for at a time. */
#define MAX_LINES 3000
#define PAGE 300

/* In door_android.go. */
extern void quevuAndroidMain(char *files, char *cache, char *zone, char *args);

/* What the screen has to know of a console that changed; in Core.java too. */
enum {
    NEWS = 1,
    NEWS_LIVE = 2,   /* there is output nobody has seen                  */
    NEWS_OTHERS = 4, /* the lines are others: no place in them is good   */
    NEWS_PLACE = 8   /* the model says which one is the first in sight   */
};

typedef struct console {
    struct console *next;
    uint32_t        id;
    qv_console      m;
    int             news;         /* since the screen was told                  */
    uint16_t       *find_status;  /* how the last step of a search went         */
    uint64_t        find_resume;  /* where the next step starts, if asked again */
    char           *last_query;   /* and what "again" means                     */
    int             last_newer;
    int64_t         last_since, last_until;
    int             find_offer;   /* a search ran out of recent output          */
    int             find_history; /* the user allowed searches into the history */
    int             was_following;
} console;

/* The Java side: the class and what is called in it. */
JNIEnv          *qv_env;
jclass           qv_core;
static jclass    jstring_class;
static jmethodID j_tab_closable;
static jmethodID j_open, j_close, j_console_add, j_tab_title, j_tab_remove, j_tab_note, j_text, j_refresh, j_over,
    j_show, j_time, j_controls_add, j_tab_verbs, j_control_add, j_control_state, j_control_remove, j_menu_add,
    j_menu_set, j_menu_remove;

static int      wake_fd[2] = {-1, -1};
static console *consoles;

/* The thread that called Run waits here for the window to end. */
static pthread_mutex_t run_lock = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t  run_over = PTHREAD_COND_INITIALIZER;
static uint16_t       *run_title; /* not null: Run was called, nothing is up yet */
static int             running;
static int             main_over; /* main returned: the process is to end */

static int up; /* the window exists; main thread only */

/* ---- calls into Java ---- */

void qv_java_check(const char *where)
{
    if ((*qv_env)->ExceptionCheck(qv_env)) {
        (*qv_env)->ExceptionDescribe(qv_env);
        (*qv_env)->FatalError(qv_env, where);
    }
}

jstring qv_java_text(const uint16_t *s)
{
    static const uint16_t none[1] = {0};
    if (!s)
        s = none;
    return (*qv_env)->NewString(qv_env, s, (jsize)qv_wlen(s));
}

jmethodID qv_java_method(const char *name, const char *sig)
{
    jmethodID m = (*qv_env)->GetStaticMethodID(qv_env, qv_core, name, sig);
    qv_java_check("quevu: its own methods");
    return m;
}

static jobjectArray jlabels(const qv_verbs *vs)
{
    jobjectArray a = (*qv_env)->NewObjectArray(qv_env, (jsize)vs->n, jstring_class, NULL);
    uint32_t     i;
    for (i = 0; a && i < vs->n; i++) {
        jstring s = qv_java_text(vs->v[i].label);
        (*qv_env)->SetObjectArrayElement(qv_env, a, (jsize)i, s);
        (*qv_env)->DeleteLocalRef(qv_env, s);
    }
    return a;
}

/* What tells the verbs apart: the number and the attributes of each. */
static jintArray jmarks(const qv_verbs *vs)
{
    jintArray a = (*qv_env)->NewIntArray(qv_env, (jsize)(vs->n * 2));
    uint32_t  i;
    for (i = 0; a && i < vs->n; i++) {
        jint v[2] = {(jint)vs->v[i].id, (jint)vs->v[i].attrs};
        (*qv_env)->SetIntArrayRegion(qv_env, a, (jsize)(i * 2), 2, v);
    }
    return a;
}

static console *find(uint32_t id)
{
    console *c;
    for (c = consoles; c && c->id != id; c = c->next)
        ;
    return c;
}

static void ask(uint32_t id, const qv_req *r)
{
    qv_emit(QUEVU_EV_CONSOLE_REQUEST, id, r->op, r->n, r->seq);
}

static void ask_all(uint32_t id, const qv_reqs *rs)
{
    int i;
    for (i = 0; i < rs->n; i++)
        ask(id, &rs->r[i]);
}

static void console_drop(uint32_t id)
{
    console **p, *c;
    for (p = &consoles; (c = *p) != NULL; p = &c->next) {
        if (c->id == id) {
            *p = c->next;
            qv_console_free(&c->m);
            free(c->find_status);
            free(c->last_query);
            free(c);
            return;
        }
    }
}

static void say(console *k, uint16_t *status)
{
    free(k->find_status);
    k->find_status = status;
}

/* With the search goes any leave to look into the history. */
static void search_over(console *k)
{
    say(k, NULL);
    k->find_resume = 0;
    k->find_offer = 0;
    k->find_history = 0;
}

/*
 * The console changed. Back on the live output, the search is over. Only
 * on the way back: one made while following has things to say too.
 */
static void changed(console *k, int news)
{
    int following = k->m.status == QV_FOLLOWING;
    if (following && !k->was_following)
        search_over(k);
    k->was_following = following;
    k->news |= NEWS | news;
}

/* ---- what the host asks for ---- */

int qv_window_up(void)
{
    return up;
}

void qv_tab_remove(uint32_t id)
{
    if (!qv_host_leaves(id))
        return;
    console_drop(id);
    (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_tab_remove, (jint)id);
    qv_java_check("quevu: a tab that goes");
    qv_host_left(id);
}

void qv_window_over(void)
{
    if (!qv_host_quit())
        return;
    (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_close);
    qv_java_check("quevu: close");
    qv_host_over();
    qv_detach();
    while (consoles)
        console_drop(consoles->id);
    up = 0;
    pthread_mutex_lock(&run_lock);
    running = 0;
    pthread_cond_broadcast(&run_over);
    pthread_mutex_unlock(&run_lock);
}

/* Returns 1 if the window is over. */
static int apply(qv_cmd *c)
{
    console *k;
    qv_req   r;
    qv_reqs  rs;

    switch (c->kind) {
    case QV_CONSOLE_ADD:
        k = qv_alloc(sizeof *k);
        k->id = c->id;
        qv_console_init(&k->m, MAX_LINES, PAGE);
        k->next = consoles;
        consoles = k;
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_console_add, (jint)c->id, qv_java_text(c->text), (jint)c->weight);
        r = qv_console_follow(&k->m);
        ask(k->id, &r);
        break;
    case QV_TAB_TITLE:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_tab_title, (jint)c->id, qv_java_text(c->text));
        break;
    case QV_TAB_CLOSABLE:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_tab_closable, (jint)c->id);
        break;
    case QV_TAB_SELECT:
        /* The guests know whether it can come now. */
        qv_host_select(c->id);
        break;
    case QV_TAB_REMOVE:
        qv_tab_remove(c->id);
        break;
    case QV_TAB_NOTE:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_tab_note, (jint)c->id, qv_java_text(c->text));
        break;
    case QV_TEXT:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_text, (jint)c->id, qv_java_text(c->text));
        break;
    case QV_DELIVER:
        if ((k = find(c->id)) != NULL) {
            int news = c->a == QUEVU_OP_LIVE && c->nlines ? NEWS_LIVE : c->a == QUEVU_OP_FOLLOW ? NEWS_OTHERS : 0;
            /* A line found alone is placed again as its neighbours come. */
            if (k->m.placing)
                news |= NEWS_PLACE;
            qv_console_deliver(&k->m, c->a, c->full, c->lines, c->nlines);
            c->nlines = 0;
            if (c->a == QUEVU_OP_BEFORE)
                qv_console_offer_history(&k->m, c->history);
            changed(k, news);
        }
        break;
    case QV_GOTO:
        if ((k = find(c->id)) != NULL) {
            int64_t origin = k->m.origin;
            size_t  held = k->m.len;
            qv_console_goto(&k->m, c->lines, c->nlines, c->seq, c->history, &rs);
            c->nlines = 0;
            changed(k, NEWS_PLACE | (k->m.origin != origin || k->m.len != held ? NEWS_OTHERS : 0));
            ask_all(k->id, &rs);
        }
        break;
    case QV_FIND_STATUS:
        if ((k = find(c->id)) != NULL) {
            say(k, c->text);
            c->text = NULL;
            k->find_resume = c->seq;
            k->find_offer = c->history;
            changed(k, 0);
        }
        break;
    case QV_CONSOLE_TIME:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_time, (jint)c->id, (jboolean)(c->full != 0));
        break;
    case QV_CONTROLS_ADD:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_controls_add, (jint)c->id, qv_java_text(c->text), (jint)c->weight);
        break;
    case QV_TAB_VERBS:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_tab_verbs, (jint)c->id, jmarks(&c->verbs), jlabels(&c->verbs));
        break;
    case QV_CONTROL_ADD:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_control_add, (jint)c->tab, (jint)c->id, qv_java_text(c->text));
        break;
    case QV_CONTROL_STATE:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_control_state, (jint)c->id, (jint)c->a, (jint)c->b, qv_java_text(c->text),
                                     jmarks(&c->verbs), jlabels(&c->verbs));
        break;
    case QV_CONTROL_REMOVE:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_control_remove, (jint)c->id);
        break;
    case QV_MENU_ADD:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_menu_add, (jint)c->id, (jint)c->tab, qv_java_text(c->text), (jint)c->b);
        break;
    case QV_MENU_SET:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_menu_set, (jint)c->id, qv_java_text(c->text), (jint)c->b);
        break;
    case QV_MENU_REMOVE:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_menu_remove, (jint)c->id);
        break;
    case QV_SHOW:
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_show, (jboolean)(c->full != 0));
        break;
    case QV_HOST_ADD:
        qv_host_add(c);
        break;
    case QV_CALL:
        qv_host_call(c);
        break;
    case QV_QUIT:
        qv_window_over();
        return !up;
    default:
        break;
    }
    return 0;
}

static void drain(int starting)
{
    qv_cmd  *c = qv_drain();
    console *k;
    int      gone = 0;

    while (c) {
        qv_cmd *next = c->next;
        /* As in the other windows: nothing is applied after a quit, and one
         * from before there was a window does not count. */
        if (!gone && !(starting && c->kind == QV_QUIT)) {
            (*qv_env)->PushLocalFrame(qv_env, 8);
            gone = apply(c);
            qv_java_check("quevu: a command");
            (*qv_env)->PopLocalFrame(qv_env, NULL);
        }
        qv_cmd_free(c);
        c = next;
    }
    if (gone)
        return;
    /* The list on the screen hears of a change before it draws again. */
    for (k = consoles; k; k = k->next) {
        if (k->news) {
            jint news = k->news;
            k->news = 0;
            (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_refresh, (jint)k->id, news);
            qv_java_check("quevu: refresh");
        }
    }
    qv_host_jobs();
}

static int on_wake(int fd, int events, void *data)
{
    char      buf[64];
    uint16_t *title;
    int       over;

    (void)events;
    (void)data;
    while (read(fd, buf, sizeof buf) > 0)
        ;
    pthread_mutex_lock(&run_lock);
    title = run_title;
    run_title = NULL;
    over = main_over;
    pthread_mutex_unlock(&run_lock);

    if (title) {
        (*qv_env)->PushLocalFrame(qv_env, 8);
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_open, qv_java_text(title));
        qv_java_check("quevu: open");
        (*qv_env)->PopLocalFrame(qv_env, NULL);
        free(title);
        up = 1;
        /* What was queued before there was a window is on it when it shows. */
        qv_begin();
        drain(1);
        qv_attach(&up);
        qv_emit(QUEVU_EV_READY, 0, 0, 0, 0);
    }
    if (up)
        drain(0);
    if (over) {
        (*qv_env)->CallStaticVoidMethod(qv_env, qv_core, j_over);
        qv_java_check("quevu: over");
    }
    return 1;
}

/* ---- from other threads ---- */

void qv_android_wake(void)
{
    /* If the pipe is full there is already a wake on its way. */
    while (write(wake_fd[1], "", 1) < 0 && errno == EINTR)
        ;
}

int qv_android_available(void)
{
    return wake_fd[1] >= 0;
}

/* main returned. */
void qv_android_over(void)
{
    pthread_mutex_lock(&run_lock);
    main_over = 1;
    pthread_mutex_unlock(&run_lock);
    qv_android_wake();
}

int qv_win_run(const uint16_t *title)
{
    if (!qv_android_available())
        return -1;
    pthread_mutex_lock(&run_lock);
    if (running) {
        pthread_mutex_unlock(&run_lock);
        return 1;
    }
    running = 1;
    run_title = qv_wdup(title);
    qv_android_wake();
    while (running)
        pthread_cond_wait(&run_over, &run_lock);
    pthread_mutex_unlock(&run_lock);
    return 0;
}

/* ---- called from Java ---- */

/*
 * What the program writes to its standard output goes nowhere on Android.
 * It is sent to the log of the system, line by line.
 */
static void *copy_output(void *p)
{
    FILE *in = fdopen((int)(intptr_t)p, "r");
    char  line[2048];
    while (in && fgets(line, sizeof line, in))
        __android_log_write(ANDROID_LOG_INFO, TAG, line);
    return NULL;
}

static void catch_output(void)
{
    int       fd[2];
    pthread_t t;
    if (pipe(fd))
        return;
    setvbuf(stdout, NULL, _IOLBF, 0);
    setvbuf(stderr, NULL, _IONBF, 0);
    if (pthread_create(&t, NULL, copy_output, (void *)(intptr_t)fd[0])) {
        close(fd[0]);
        close(fd[1]);
        return;
    }
    pthread_detach(t);
    dup2(fd[1], STDOUT_FILENO);
    dup2(fd[1], STDERR_FILENO);
    close(fd[1]);
}

static char *utf8(JNIEnv *e, jstring s)
{
    const char *p = (*e)->GetStringUTFChars(e, s, NULL);
    char       *copy = strdup(p ? p : "");
    if (p)
        (*e)->ReleaseStringUTFChars(e, s, p);
    return copy;
}

static void n_start(JNIEnv *e, jclass cls, jobject app, jstring files, jstring cache, jstring zone, jstring args)
{
    char *f, *c, *z, *a;

    if (wake_fd[1] >= 0)
        return;
    qv_env = e;
    qv_core = (*e)->NewGlobalRef(e, cls);
    jstring_class = (*e)->NewGlobalRef(e, (*e)->FindClass(e, "java/lang/String"));
    j_open = qv_java_method("open", "(Ljava/lang/String;)V");
    j_close = qv_java_method("close", "()V");
    j_console_add = qv_java_method("consoleAdd", "(ILjava/lang/String;I)V");
    j_tab_title = qv_java_method("tabTitle", "(ILjava/lang/String;)V");
    j_tab_remove = qv_java_method("tabRemove", "(I)V");
    j_tab_closable = qv_java_method("tabClosable", "(I)V");
    j_tab_note = qv_java_method("tabNote", "(ILjava/lang/String;)V");
    j_text = qv_java_method("text", "(ILjava/lang/String;)V");
    j_refresh = qv_java_method("refresh", "(II)V");
    j_over = qv_java_method("over", "()V");
    j_show = qv_java_method("show", "(Z)V");
    j_time = qv_java_method("consoleTime", "(IZ)V");
    j_controls_add = qv_java_method("controlsAdd", "(ILjava/lang/String;I)V");
    j_tab_verbs = qv_java_method("tabVerbs", "(I[I[Ljava/lang/String;)V");
    j_control_add = qv_java_method("controlAdd", "(IILjava/lang/String;)V");
    j_control_state = qv_java_method("controlState", "(IIILjava/lang/String;[I[Ljava/lang/String;)V");
    j_control_remove = qv_java_method("controlRemove", "(I)V");
    j_menu_add = qv_java_method("menuAdd", "(IILjava/lang/String;I)V");
    j_menu_set = qv_java_method("menuSet", "(ILjava/lang/String;I)V");
    j_menu_remove = qv_java_method("menuRemove", "(I)V");
    qv_host_start(app);
    catch_output();
    if (pipe2(wake_fd, O_NONBLOCK | O_CLOEXEC)) {
        wake_fd[0] = wake_fd[1] = -1;
        return;
    }
    ALooper_addFd(ALooper_forThread(), wake_fd[0], ALOOPER_POLL_CALLBACK, ALOOPER_EVENT_INPUT, on_wake, NULL);
    f = utf8(e, files), c = utf8(e, cache), z = utf8(e, zone), a = utf8(e, args);
    quevuAndroidMain(f, c, z, a);
    free(f), free(c), free(z), free(a);
}

static jint n_count(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    return k ? (jint)k->m.len : 0;
}

static jlong n_origin(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    return k ? (jlong)k->m.origin : 0;
}

static jint n_status(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    return k ? k->m.status : QV_WAITING;
}

static const qv_line *line_at(jint id, jint i)
{
    console *k = find((uint32_t)id);
    return k && i >= 0 && (size_t)i < k->m.len ? &k->m.lines[i] : NULL;
}

static jstring n_line(JNIEnv *e, jclass cls, jint id, jint i)
{
    const qv_line *l = line_at(id, i);
    (void)cls;
    return l && l->len ? (*e)->NewString(e, l->text, (jsize)l->len) : (*e)->NewStringUTF(e, "");
}

/* The colors of a line: start, length and color of each run; null if plain. */
static jintArray n_spans(JNIEnv *e, jclass cls, jint id, jint i)
{
    const qv_line *l = line_at(id, i);
    jintArray      out;
    uint32_t       s;

    (void)cls;
    if (!l || !l->nspans)
        return NULL;
    out = (*e)->NewIntArray(e, (jsize)(l->nspans * 3));
    for (s = 0; out && s < l->nspans; s++) {
        jint v[3] = {(jint)l->spans[s].start, (jint)l->spans[s].len, (jint)l->spans[s].rgb};
        (*e)->SetIntArrayRegion(e, out, (jsize)(s * 3), 3, v);
    }
    return out;
}

/* How many lines are in sight. */
static void n_rows(JNIEnv *e, jclass cls, jint id, jint rows)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    if (k && rows > 0)
        qv_console_set_rows(&k->m, (size_t)rows);
}

/* The finger moved the list: this is its first line now. */
static void n_scrolled(JNIEnv *e, jclass cls, jint id, jint first)
{
    console *k = find((uint32_t)id);
    qv_reqs  rs;
    (void)e, (void)cls;
    if (!k || first < 0)
        return;
    qv_console_scroll_to(&k->m, (size_t)first, &rs);
    ask_all(k->id, &rs);
    k->was_following = k->m.status == QV_FOLLOWING;
}

/* The first line in sight, as the model has it. */
static jint n_top(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    return k ? (jint)k->m.top : 0;
}

/* Holds the view if it follows; otherwise lets it follow, if asked to. */
static void n_hold(JNIEnv *e, jclass cls, jint id, jboolean or_follow)
{
    console *k = find((uint32_t)id);
    qv_req   r;
    (void)e, (void)cls;
    if (!k)
        return;
    if (!qv_console_pause(&k->m, &r)) {
        if (!or_follow)
            return;
        r = qv_console_follow(&k->m);
    }
    ask(k->id, &r);
    k->was_following = k->m.status == QV_FOLLOWING;
}

/*
 * One step of a search, from where the last one stopped if the question is
 * the same. It runs in the program, and never to the end of the log by
 * itself: each step has a limit, and going on is for the user to say.
 * looking is what the strip says meanwhile.
 */
static void n_find(JNIEnv *e, jclass cls, jint id, jstring text, jboolean newer, jlong since, jlong until,
                   jstring looking)
{
    console     *k = find((uint32_t)id);
    const jchar *p;
    char        *query;
    uint16_t    *said;
    uint64_t     from;
    jsize        n;
    int          same, history;

    (void)cls;
    if (!k || !up)
        return;
    p = (*e)->GetStringChars(e, text, NULL);
    query = qv_wide_to_utf8(p, (size_t)(*e)->GetStringLength(e, text), NULL);
    (*e)->ReleaseStringChars(e, text, p);
    same = k->last_query && !strcmp(k->last_query, query) && k->last_newer == newer && k->last_since == since &&
           k->last_until == until;
    from = k->find_resume && same ? k->find_resume : qv_console_find_from(&k->m, newer);
    free(k->last_query);
    k->last_query = strdup(query);
    k->last_newer = newer;
    k->last_since = since;
    k->last_until = until;
    k->find_resume = 0;
    k->find_offer = 0;
    n = (*e)->GetStringLength(e, looking);
    said = qv_alloc(((size_t)n + 1) * sizeof *said);
    (*e)->GetStringRegion(e, looking, 0, n, said);
    say(k, said);
    /*
     * The history is searched only if the user opened it here, by scrolling
     * into it or by accepting it for a search.
     */
    history = k->find_history || k->m.in_history;
    qv_set_find(k->id, query, since, until); /* the queue keeps the text */
    qv_emit(QUEVU_EV_CONSOLE_FIND, k->id, (newer ? 1u : 0u) | (history ? 2u : 0u), 0, from);
}

/* How the search goes, or null if there is none. */
static jstring n_searched(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)cls;
    return k && k->find_status && k->find_status[0]
               ? (*e)->NewString(e, k->find_status, (jsize)qv_wlen(k->find_status))
               : NULL;
}

static void n_search_over(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    if (k)
        search_over(k);
}

/* Whether there is a history to open, for the view or for the search. */
static jboolean n_offered(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    (void)e, (void)cls;
    return k && (k->m.history_offered || k->find_offer);
}

/*
 * The user opens it. Returns what is left to do: 1, the last search again
 * towards older lines; 2, towards newer ones; 0, nothing.
 */
static jint n_history(JNIEnv *e, jclass cls, jint id)
{
    console *k = find((uint32_t)id);
    qv_req   r;
    (void)e, (void)cls;
    if (!k)
        return 0;
    if (k->find_offer) {
        k->find_history = 1;
        k->find_offer = 0;
        return k->last_newer ? 2 : 1;
    }
    if (qv_console_request_history(&k->m, &r))
        ask(k->id, &r);
    return 0;
}

/* Whether a line is the one a search found. */
static jboolean n_marked(JNIEnv *e, jclass cls, jint id, jint i)
{
    console       *k = find((uint32_t)id);
    const qv_line *l = line_at(id, i);
    (void)e, (void)cls;
    return l && l->seq && k->m.has_mark && k->m.mark == l->seq;
}

/* When a line entered its log, in milliseconds; 0 for a note. */
static jlong n_time(JNIEnv *e, jclass cls, jint id, jint i)
{
    const qv_line *l = line_at(id, i);
    (void)e, (void)cls;
    return l && l->seq ? (jlong)(l->time_ns / 1000000) : 0;
}

/* A verb was pressed, of a control or of a tab, or a menu entry chosen. */
static void n_control_verb(JNIEnv *e, jclass cls, jint control, jint verb)
{
    (void)e, (void)cls;
    if (up)
        qv_emit(QUEVU_EV_CONTROL_VERB, (uint32_t)control, (uint32_t)verb, 0, 0);
}

static void n_tab_verb(JNIEnv *e, jclass cls, jint tab, jint verb)
{
    (void)e, (void)cls;
    if (up)
        qv_emit(QUEVU_EV_TAB_VERB, (uint32_t)tab, (uint32_t)verb, 0, 0);
}

/* The closing mark of a tab was pressed: the host is told, and decides. */
static void n_tab_close(JNIEnv *e, jclass cls, jint tab)
{
    (void)e, (void)cls;
    if (up)
        qv_emit(QUEVU_EV_TAB_CLOSE, (uint32_t)tab, 0, 0, 0);
}

static void n_menu(JNIEnv *e, jclass cls, jint item)
{
    (void)e, (void)cls;
    if (up)
        qv_emit(QUEVU_EV_MENU, (uint32_t)item, 0, 0, 0);
}

JNIEXPORT jint JNI_OnLoad(JavaVM *vm, void *reserved)
{
    static const JNINativeMethod methods[] = {
        {"start",
         "(Landroid/app/Application;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V",
         (void *)n_start},
        {"count", "(I)I", (void *)n_count},
        {"origin", "(I)J", (void *)n_origin},
        {"status", "(I)I", (void *)n_status},
        {"line", "(II)Ljava/lang/String;", (void *)n_line},
        {"spans", "(II)[I", (void *)n_spans},
        {"rows", "(II)V", (void *)n_rows},
        {"scrolled", "(II)V", (void *)n_scrolled},
        {"top", "(I)I", (void *)n_top},
        {"hold", "(IZ)V", (void *)n_hold},
        {"find", "(ILjava/lang/String;ZJJLjava/lang/String;)V", (void *)n_find},
        {"searched", "(I)Ljava/lang/String;", (void *)n_searched},
        {"searchOver", "(I)V", (void *)n_search_over},
        {"offered", "(I)Z", (void *)n_offered},
        {"history", "(I)I", (void *)n_history},
        {"marked", "(II)Z", (void *)n_marked},
        {"time", "(II)J", (void *)n_time},
        {"controlVerb", "(II)V", (void *)n_control_verb},
        {"tabVerb", "(II)V", (void *)n_tab_verb},
        {"tabClose", "(I)V", (void *)n_tab_close},
        {"menu", "(I)V", (void *)n_menu},
    };
    JNIEnv *e;
    jclass  cls;

    (void)reserved;
    if ((*vm)->GetEnv(vm, (void **)&e, JNI_VERSION_1_6) != JNI_OK)
        return JNI_ERR;
    cls = (*e)->FindClass(e, "com/quevu/Core");
    if (!cls || (*e)->RegisterNatives(e, cls, methods, sizeof methods / sizeof *methods) != JNI_OK ||
        !qv_host_load(e, cls))
        return JNI_ERR;
    return JNI_VERSION_1_6;
}
