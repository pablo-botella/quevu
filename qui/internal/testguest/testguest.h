/* testguest.h - a guest that keeps a record of everything it is told. */
#ifndef TESTGUEST_H
#define TESTGUEST_H

#include <windows.h>

#include "../../quevu_guest.h"

typedef struct tg_seen {
    LONG creates, destroys, shows, focuses, styles, keys;
    LONG visible, w, h, last_focus, last_key;
    LONG looping, calls, strays;
    HWND edit, button;
} tg_seen;

typedef struct tg_guest {
    quevu_guest table;
    int32_t     code; /* what create returns                 */
    int         loop; /* create runs a message loop          */
    HWND        box;
    DWORD       thread;
    volatile LONG released, take_keys;
    tg_seen     seen;
} tg_guest;

tg_guest    *tg_new(int32_t code, int loop);
quevu_guest *tg_table(tg_guest *g);
void         tg_release(tg_guest *g);
void         tg_take_keys(tg_guest *g, LONG on);
tg_seen      tg_read(tg_guest *g);
HWND         tg_focused(tg_guest *g);
void         tg_free(tg_guest *g);
void        *tg_nothing_fn(void);
void        *tg_loop_fn(void);

#endif
