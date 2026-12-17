/* testguest - see testguest.h. The record is only written by the thread of
 * the window; the tests read numbers that go one way. */
#include <stdlib.h>

#include "testguest.h"

/* Everything must come on the thread that created the guest. */
static void here(tg_guest *g)
{
    if (!g->thread)
        g->thread = GetCurrentThreadId();
    else if (g->thread != GetCurrentThreadId())
        g->seen.strays++;
}

static void loop(tg_guest *g)
{
    MSG msg;
    g->seen.looping = 1;
    while (!g->released) {
        MsgWaitForMultipleObjects(0, NULL, FALSE, 10, QS_ALLINPUT);
        while (PeekMessageW(&msg, NULL, 0, 0, PM_REMOVE)) {
            TranslateMessage(&msg);
            DispatchMessageW(&msg);
        }
    }
    g->released = 0;
    g->seen.looping = 0;
}

static int32_t create(void *ctx, const quevu_site *site)
{
    tg_guest *g = ctx;
    HINSTANCE inst = GetModuleHandleW(NULL);

    here(g);
    g->seen.creates++;
    if (site->size < sizeof *site || !site->emit)
        return -101;
    g->site = *site;
    site->emit(site->host, TG_CREATED, "created", 7);
    if (g->loop)
        loop(g);
    if (g->code)
        return g->code;
    if (site->size < sizeof *site || !site->window || !site->leave || site->dpi < 96)
        return -100;
    g->box = CreateWindowExW(WS_EX_CONTROLPARENT, L"STATIC", L"", WS_CHILD | WS_VISIBLE, 0, 0, 10, 10,
                             site->parent, NULL, inst, NULL);
    g->seen.edit = CreateWindowExW(WS_EX_CLIENTEDGE, L"EDIT", L"guest", WS_CHILD | WS_VISIBLE | WS_TABSTOP, 10, 10, 200,
                                   24, g->box, NULL, inst, NULL);
    g->seen.button = CreateWindowExW(0, L"BUTTON", L"Guest button", WS_CHILD | WS_VISIBLE | WS_TABSTOP, 10, 44, 120, 28,
                                     g->box, NULL, inst, NULL);
    SendMessageW(g->seen.edit, WM_SETFONT, (WPARAM)site->font, 1);
    SendMessageW(g->seen.button, WM_SETFONT, (WPARAM)site->font, 1);
    return 0;
}

static void resize(void *ctx, int32_t w, int32_t h)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.w = w, g->seen.h = h;
    MoveWindow(g->box, 0, 0, w, h, TRUE);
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
    SetFocus(how == QUEVU_FOCUS_BACKWARD ? g->seen.button : g->seen.edit);
}

static int32_t key(void *ctx, uint32_t k, uint32_t mods)
{
    tg_guest *g = ctx;
    (void)mods;
    here(g);
    g->seen.last_key = (LONG)k;
    g->seen.keys++;
    return g->take_keys;
}

static void style(void *ctx, const quevu_site *site)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.styles++;
    SendMessageW(g->seen.edit, WM_SETFONT, (WPARAM)site->font, 1);
    SendMessageW(g->seen.button, WM_SETFONT, (WPARAM)site->font, 1);
}

static void destroy(void *ctx)
{
    tg_guest *g = ctx;
    here(g);
    g->seen.destroys++;
    DestroyWindow(g->box);
    g->site.emit(g->site.host, TG_DESTROYED, NULL, 0);
}

static void call_nothing(void *ctx, void *window)
{
    tg_guest *g = ctx;
    if (IsWindow(window))
        g->seen.calls++;
}

static void call_burst(void *ctx, void *window)
{
    tg_guest *g = ctx;
    uint32_t  i;
    (void)window;
    for (i = 0; i < TG_BURST; i++)
        g->site.emit(g->site.host, TG_NUMBER, &i, sizeof i);
    g->seen.calls++;
}

static void call_loop(void *ctx, void *window)
{
    tg_guest *g = ctx;
    loop(g);
    if (IsWindow(window))
        g->seen.calls++;
}

tg_guest *tg_new(int32_t code, int loops)
{
    tg_guest *g = calloc(1, sizeof *g);
    g->code = code;
    g->loop = loops;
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

void tg_release(tg_guest *g)
{
    g->released = 1;
}

void tg_take_keys(tg_guest *g, LONG on)
{
    g->take_keys = on;
}

tg_seen tg_read(tg_guest *g)
{
    return g->seen;
}

HWND tg_focused(tg_guest *g)
{
    GUITHREADINFO gi = {0};
    gi.cbSize = sizeof gi;
    return g->thread && GetGUIThreadInfo(g->thread, &gi) ? gi.hwndFocus : NULL;
}

void tg_free(tg_guest *g)
{
    free(g);
}

void *tg_nothing_fn(void)
{
    return (void *)call_nothing;
}

void *tg_burst_fn(void)
{
    return (void *)call_burst;
}

void *tg_loop_fn(void)
{
    return (void *)call_loop;
}
