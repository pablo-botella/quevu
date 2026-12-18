/* testguest_android.h - the guest of the tests, on Android. */
#ifndef TESTGUEST_ANDROID_H
#define TESTGUEST_ANDROID_H

#include <android/looper.h>
#include <jni.h>
#include <pthread.h>

#include "../../quevu_guest.h"

/* What it sends to its side of the program. */
#define TG_CREATED   1u /* "created", from create */
#define TG_DESTROYED 2u /* no bytes, from destroy */
#define TG_NUMBER    3u /* a uint32_t: 0, 1, 2... */
#define TG_BURST     5000u

/* What it can be told to do, by a call. */
enum {
    TG_NOTHING,
    TG_SEND,      /* TG_BURST numbers                                     */
    TG_WAIT,      /* is not over until tg_release                         */
    TG_NOBODY,    /* asks for a screen nobody has                         */
    TG_ASK,       /* opens the picker of files, and waits for it          */
    TG_TYPE,      /* writes in the box                                    */
    TG_LOOK,      /* sets typed, in_place and focused                     */
    TG_REMAKE,    /* the system makes the screen again                    */
    TG_BACK,      /* the user presses Back                                */
    TG_LANDSCAPE, /* the phone is turned                                  */
    TG_PORTRAIT,  /* and turned back                                      */
    TG_NIGHT,     /* the dark theme comes, where a program may ask for it */
    TG_DAY        /* and goes                                             */
};

typedef struct tg_seen {
    int32_t creates, destroys, shows, focuses, styles, keys;
    int32_t visible, w, h, last_focus, last_key;
    int32_t calls, waiting, answers, result, chosen, opened;
    int32_t typed, in_place, focused;
    int32_t strays, pressed;
} tg_seen;

typedef struct tg_guest {
    quevu_guest      table;
    int32_t          code; /* what create returns */
    quevu_site       site;
    quevu_android   *window;
    jobject          edit;
    pthread_t        thread;
    int              known, fd;
    ALooper         *looper;
    uint32_t         held;
    volatile int32_t take_keys;
    int32_t          what;   /* the next call                              */
    char            *press;  /* what the user presses while its call waits */
    int32_t          remake; /* the screen is made again while it waits    */
    tg_seen          seen;
} tg_guest;

tg_guest    *tg_new(int32_t code);
quevu_guest *tg_table(tg_guest *g);
void        *tg_do_fn(void);
void         tg_release(tg_guest *g);
/*
 * While the call of the guest waits no other runs, a hand neither. So the
 * thread of the window does these from its loop, as it does tg_release:
 * the user presses what says a text, or the system makes the screen again.
 */
void         tg_press_now(tg_guest *g, const char *text);
void         tg_remake_now(tg_guest *g);
void         tg_take_keys(tg_guest *g, int32_t on);
tg_seen      tg_read(tg_guest *g);
void         tg_free(tg_guest *g);
int          tg_api(void);

#endif
