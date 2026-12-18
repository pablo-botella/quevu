/*
 * qv_android.h - what the two files of the Android window share:
 * qv_win_android.c, the window itself, and qv_host_android.c, the tabs it
 * lends and the calls it runs. All of it is for the thread of the window.
 */
#ifndef QV_ANDROID_H
#define QV_ANDROID_H

#include <jni.h>

#include "qv.h"

extern JNIEnv *qv_env;  /* of the thread of the window, and only for it */
extern jclass  qv_core; /* com.quevu.Core                               */

/*
 * An exception in our own Java, or left by a guest, is a bug: it is
 * written to the log and ends the program, rather than leaving half a
 * window.
 */
void      qv_java_check(const char *where);
jstring   qv_java_text(const uint16_t *s);
jmethodID qv_java_method(const char *name, const char *sig); /* a static one, of Core */

/* ---- the window, for the guests ---- */

int  qv_window_up(void);
/* Takes a tab away, or leaves it for when what its guest is doing ends. */
void qv_tab_remove(uint32_t id);
/* The window goes and Run returns, or both wait for the same. */
void qv_window_over(void);

/* ---- the guests, for the window ---- */

/* Gives Core its native methods. Returns 0 if it cannot. */
int  qv_host_load(JNIEnv *env, jclass core);
void qv_host_start(jobject app);
void qv_host_add(const qv_cmd *c);
void qv_host_call(const qv_cmd *c);
/* A tab is asked to the front: it comes, or it waits for its guest to be in. */
void qv_host_select(uint32_t id);
/* A tab is about to go. Returns 0 if it has to stay for now. */
int  qv_host_leaves(uint32_t id);
/* It went. */
void qv_host_left(uint32_t id);
/* After the commands: what waits to run gets its turn. */
void qv_host_jobs(void);
/* The window is about to go. Returns 0 if it has to stay for now. */
int  qv_host_quit(void);
/* It went. */
void qv_host_over(void);

#endif /* QV_ANDROID_H */
