/* hands_android.h - what a user sees and does, for the tests. */
#ifndef HANDS_ANDROID_H
#define HANDS_ANDROID_H

#include <stdint.h>

/* All of them are quevu_calls, and take one of these. */
typedef struct tg_hand {
    char   *text;   /* what to press or to write              */
    int32_t number; /* which line, how far, or which moment   */
    int32_t done;   /* there was such a thing                 */
    char   *seen;   /* what is read; whoever asked frees it   */
} tg_hand;

void *tg_screen_fn(void); /* every text in sight, one in each line               */
void *tg_press_fn(void);  /* presses what says text, or is called so             */
void *tg_down_fn(void);   /* puts the finger on what says text...                */
void *tg_up_fn(void);     /* ...and takes it away, from the same place           */
void *tg_where_fn(void);  /* where that is: left, top, width and height          */
void *tg_write_fn(void);  /* writes in the box that is in sight                  */
void *tg_pick_fn(void);   /* keeps the finger on a line of those in sight        */
void *tg_tap_fn(void);    /* taps on one                                         */
void *tg_drag_fn(void);   /* moves the lines: so many pixels down                */
void *tg_clip_fn(void);   /* reads what was copied                               */
void *tg_word_fn(void);   /* a word of the system, as the device says it         */
void *tg_enter_fn(void);  /* the key of the keyboard on the screen that searches */
void *tg_day_fn(void);    /* chooses a day: 20010203                             */
void *tg_hour_fn(void);   /* chooses an hour: 405 is five past four              */

#endif
