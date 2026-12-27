package com.quevu;

import android.app.Activity;
import android.app.ActivityManager;
import android.app.Application;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.MutableContextWrapper;
import android.content.res.Configuration;
import android.os.Handler;
import android.os.Looper;
import android.util.Log;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.TimeZone;

/**
 * The window, apart from any screen: what qv_win_android.c tells it stays
 * here, and the screen of the moment, if there is one, is told too. All of
 * it on the main thread.
 */
final class Core {
    // QV_WAITING and the rest, in qv.h.
    static final int FOLLOWING = 1, PAUSED = 2, PAUSED_FULL = 3;
    // QUEVU_LIGHT_*, QUEVU_VERB_* and QUEVU_MENU_*, in quevu_ui.h.
    static final int BLINK = 1, HOLLOW = 2;
    static final int VERB_DISABLED = 1;
    static final int MENU_SEPARATOR = 1, MENU_CHECKED = 2, MENU_DISABLED = 4, MENU_SUBMENU = 8;
    // QUEVU_TEXT_*, there too.
    static final int TEXT_HISTORY_OFFER = 5, TEXT_LOOKING = 6, TEXT_FIND_CUE = 7, TEXT_FROM = 8, TEXT_TO = 9,
            TEXT_HISTORY = 10, TEXT_MENU_HOLD = 11, TEXT_MENU_COPY = 12, TEXT_MENU_FIND = 13,
            TEXT_MENU_FIND_OLDER = 14, TEXT_MENU_FIND_NEWER = 15, TEXT_MENU_TIME = 16;
    // NEWS_LIVE and the rest, in qv_win_android.c.
    static final int NEWS_LIVE = 2, NEWS_OTHERS = 4, NEWS_PLACE = 8;
    // QUEVU_KEY_* and QUEVU_MOD_*, in quevu_guest.h.
    static final int KEY_ENTER = 1, KEY_ESCAPE = 2, KEY_TAB = 3, KEY_F3 = 4, KEY_FIND = 5, KEY_BACK = 6;
    static final int MOD_SHIFT = 1, MOD_CTRL = 2, MOD_ALT = 4;

    /** Verbs as they come: a number and attributes for each, and its words. */
    static final class Verbs {
        static final Verbs NONE = new Verbs(new int[0], new String[0]);
        final int[] marks;
        final String[] labels;

        Verbs(int[] marks, String[] labels) {
            this.marks = marks;
            this.labels = labels;
        }

        boolean same(Verbs v) {
            return Arrays.equals(marks, v.marks) && Arrays.equals(labels, v.labels);
        }
    }

    static final class Control {
        int id;
        String name;
        int rgb = 0x808080;
        int light = HOLLOW;
        String state = "";
        Verbs verbs = Verbs.NONE;
    }

    /**
     * Where a guest lives. It goes from one screen to the next with all that
     * is in it.
     */
    static final class Place extends FrameLayout {
        private final int tab;

        Place(int tab) {
            super(context);
            this.tab = tab;
        }

        @Override
        protected void onSizeChanged(int w, int h, int oldW, int oldH) {
            super.onSizeChanged(w, h, oldW, oldH);
            placed(tab, w, h);
        }
    }

    static final class Tab {
        int id;
        int weight;
        String title;
        String note = "";
        boolean unseen;
        // It carries a mark to ask for it to be closed.
        boolean closable;
        // A console: the time of each line, and what is asked of it.
        boolean time;
        boolean searching, rangeOpen;
        String query = "";
        long since, until; // in milliseconds; 0: no limit
        // The lines being picked, by the number that stays with each.
        boolean picking;
        long anchor, caret;
        // Where its view is: the first line in sight, by a number that stays
        // with the line, and how far up it is. Each new screen begins here.
        long at;
        int offset;
        // Whether its last line is wholly in sight, and how many lines the
        // model was told it has.
        boolean end;
        int rows;
        // A table of controls; null in a console.
        ArrayList<Control> controls;
        Verbs verbs = Verbs.NONE;
        // A guest; null in the others.
        Place place;
        String look;

        boolean isConsole() {
            return controls == null && place == null;
        }
    }

    static final class Item {
        int id;
        int parent;
        int attrs;
        String label;
    }

    static final ArrayList<Tab> tabs = new ArrayList<>();
    static final ArrayList<Item> items = new ArrayList<>();
    static final String[] texts = new String[32];
    static String title = "";
    static int front;
    static boolean ended;
    static Screen screen;
    // The context of what outlives a screen: it is always the one of the
    // moment, or the application when there is none.
    static MutableContextWrapper context;

    private static final Handler main = new Handler(Looper.getMainLooper());
    private static boolean loaded;

    /** A new screen: from here on it shows what there is. The first one starts the program. */
    static void screenHere(final Screen s, String args) {
        boolean again = loaded;
        screen = s;
        Application app = s.getApplication();
        if (context == null)
            context = new MutableContextWrapper(s);
        context.setBaseContext(s);
        if (!loaded) {
            loaded = true;
            System.loadLibrary("quevu");
            Background.load();
            start(app, app.getFilesDir().getPath(), app.getCacheDir().getPath(),
                    TimeZone.getDefault().getID(), args);
        }
        activity(s);
        Background.screenHere(s);
        s.rebuild();
        // What was made with other colors is made again.
        for (Tab t : new ArrayList<>(tabs)) {
            if (t.place != null && !look().equals(t.look)) {
                t.look = look();
                style(t.id);
            }
        }
        // The keyboard goes back to the tab in front, as when it is chosen,
        // once the new screen is in its window.
        if (again)
            s.getWindow().getDecorView().post(new Runnable() {
                @Override
                public void run() {
                    if (screen == s && front != 0)
                        inFront(front, true);
                }
            });
    }

    static void screenGone(Screen s) {
        if (screen != s)
            return;
        Background.screenGone();
        screen = null;
        context.setBaseContext(s.getApplication());
        activity(null);
        // It is not to come back: neither is what it had opened.
        if (s.isFinishing())
            abandoned();
    }

    /** The user took the program out of the recent ones, and it goes on. */
    static void taskGone() {
        if (screen == null)
            abandoned();
    }

    /** What a view takes from its context when it is made, and keeps. */
    private static String look() {
        Configuration c = context.getResources().getConfiguration();
        return (screen == null) + " " + (c.uiMode & Configuration.UI_MODE_NIGHT_MASK) + " " + c.fontScale + " "
                + c.densityDpi;
    }

    // In qv_win_android.c.
    static native void start(Application app, String files, String cache, String zone, String args);
    static native int count(int tab);
    static native long origin(int tab);
    static native int status(int tab);
    static native String line(int tab, int i);
    static native int[] spans(int tab, int i);
    static native long time(int tab, int i);
    static native boolean marked(int tab, int i);
    static native int top(int tab);
    static native void rows(int tab, int n);
    static native void scrolled(int tab, int first);
    static native void hold(int tab, boolean orFollow);
    static native void find(int tab, String text, boolean newer, long since, long until, String looking);
    static native String searched(int tab);
    static native void searchOver(int tab);
    static native boolean offered(int tab);
    static native int history(int tab);
    static native void controlVerb(int control, int verb);
    static native void tabVerb(int tab, int verb);
    static native void tabClose(int tab);
    static native void menu(int item);
    // In qv_host_android.c.
    private static native void jobs();
    private static native void inFront(int tab, boolean chosen);
    private static native void placed(int tab, int w, int h);
    private static native void style(int tab);
    static native boolean key(int key, int mods);
    static native void answer(int request, int result, Intent data);
    private static native void abandoned();
    private static native void activity(Activity a);
    static native boolean back();

    static Tab find(int id) {
        for (Tab t : tabs)
            if (t.id == id)
                return t;
        return null;
    }

    private static Item findItem(int id) {
        for (Item i : items)
            if (i.id == id)
                return i;
        return null;
    }

    static String textOf(int id) {
        return texts[id] == null ? "" : texts[id];
    }

    /** The same, of an entry of a menu: without what is for a keyboard. */
    static String wordsOf(int id) {
        return Menus.words(textOf(id));
    }

    // Called from qv_win_android.c.

    static void open(String name) {
        title = name;
        changed();
    }

    static void close() {
        for (Tab t : tabs)
            if (t.place != null)
                take(t.place, null);
        tabs.clear();
        items.clear();
        front = 0;
        changed();
    }

    static void show(boolean visible) {
        // Away it goes; coming back is for the user to decide: Android
        // lets no program bring itself to the front.
        if (!visible && screen != null)
            screen.away();
    }

    private static Tab tabAdd(int id, String name, int weight) {
        Tab t = new Tab();
        t.id = id;
        t.title = name;
        t.weight = weight;
        // The heavier, the nearer the start; of two alike, the first one.
        int at = 0;
        while (at < tabs.size() && tabs.get(at).weight >= weight)
            at++;
        tabs.add(at, t);
        if (front == 0) {
            front = id;
            inFront(id, false);
        }
        return t;
    }

    static void consoleAdd(int id, String name, int weight) {
        tabAdd(id, name, weight);
        changed();
    }

    static void consoleTime(int id, boolean on) {
        Tab t = find(id);
        if (t != null && t.time != on) {
            t.time = on;
            refresh(id, 0);
        }
    }

    static ViewGroup hostAdd(int id, String name, int weight) {
        Tab t = tabAdd(id, name, weight);
        t.place = new Place(id);
        t.look = look();
        changed();
        return t.place;
    }

    /** Puts the place of a guest in another parent, or in none. */
    static void take(Place p, ViewGroup parent) {
        ViewGroup old = (ViewGroup) p.getParent();
        if (old == parent)
            return;
        if (old != null)
            old.removeView(p);
        if (parent != null)
            parent.addView(p, new FrameLayout.LayoutParams(-1, -1));
    }

    static void controlsAdd(int id, String name, int weight) {
        tabAdd(id, name, weight).controls = new ArrayList<>();
        changed();
    }

    static void tabTitle(int id, String name) {
        Tab t = find(id);
        if (t != null) {
            t.title = name;
            changed();
        }
    }

    static void tabClosable(int id) {
        Tab t = find(id);
        if (t != null && !t.closable) {
            t.closable = true;
            changed();
        }
    }

    static void tabSelect(int id) {
        Tab t = find(id);
        if (t == null)
            return;
        if (front != id && screen != null)
            screen.hideKeyboard();
        front = id;
        t.unseen = false;
        changed();
        inFront(id, true);
    }

    static void tabRemove(int id) {
        Tab t = find(id);
        if (t == null)
            return;
        int at = tabs.indexOf(t);
        tabs.remove(at);
        if (t.place != null)
            take(t.place, null);
        boolean was = front == id;
        if (was)
            front = tabs.isEmpty() ? 0 : tabs.get(Math.min(at, tabs.size() - 1)).id;
        changed();
        if (was)
            inFront(front, false);
    }

    static void tabNote(int id, String note) {
        Tab t = find(id);
        if (t != null) {
            t.note = note;
            if (screen != null && id == front)
                screen.showNote();
        }
    }

    static void tabVerbs(int id, int[] marks, String[] labels) {
        Tab t = find(id);
        Verbs v = new Verbs(marks, labels);
        if (t != null && !t.verbs.same(v)) {
            t.verbs = v;
            if (id == front)
                changed();
        }
    }

    static void controlAdd(int tab, int id, String name) {
        Tab t = find(tab);
        if (t == null || t.controls == null)
            return;
        Control c = new Control();
        c.id = id;
        c.name = name;
        t.controls.add(c);
        if (tab == front)
            changed();
    }

    static void controlState(int id, int rgb, int light, String state, int[] marks, String[] labels) {
        for (Tab t : tabs) {
            if (t.controls == null)
                continue;
            for (Control c : t.controls) {
                if (c.id != id)
                    continue;
                c.rgb = rgb;
                c.light = light;
                c.state = state;
                // The same verbs leave the buttons alone: there may be a
                // finger on one.
                Verbs v = new Verbs(marks, labels);
                if (!c.verbs.same(v))
                    c.verbs = v;
                if (screen != null && t.id == front)
                    screen.showControl(c);
                return;
            }
        }
    }

    static void controlRemove(int id) {
        for (Tab t : tabs) {
            if (t.controls == null)
                continue;
            for (Control c : t.controls) {
                if (c.id == id) {
                    t.controls.remove(c);
                    if (t.id == front)
                        changed();
                    return;
                }
            }
        }
    }

    static void menuAdd(int id, int parent, String label, int attrs) {
        Item i = new Item();
        i.id = id;
        i.parent = parent;
        i.label = label;
        i.attrs = attrs;
        items.add(i);
        if (screen != null)
            screen.showMenuButton();
    }

    static void menuSet(int id, String label, int attrs) {
        Item i = findItem(id);
        if (i != null) {
            i.label = label;
            // Whether it opens a menu of its own does not change.
            i.attrs = (attrs & ~MENU_SUBMENU) | (i.attrs & MENU_SUBMENU);
        }
    }

    static void menuRemove(int id) {
        Item i = findItem(id);
        if (i == null)
            return;
        items.remove(i);
        for (Item under : new ArrayList<>(items))
            if (under.parent == id)
                menuRemove(under.id);
        if (screen != null)
            screen.showMenuButton();
    }

    static void text(int id, String text) {
        if (id >= 0 && id < texts.length) {
            texts[id] = text;
            if (screen != null)
                screen.showTexts();
        }
    }

    /** Jobs run from a message of the loop, and not from whatever asked for them. */
    static void later() {
        main.post(new Runnable() {
            @Override
            public void run() {
                jobs();
            }
        });
    }

    /** The guest of a tab gives the keyboard back. */
    static void leave(int tab) {
        if (screen != null && tab == front)
            screen.leave();
    }

    /** Opens a screen of somebody else. What it ends with goes to answer. */
    static boolean openOther(Intent intent, int request) {
        // The system opens nothing for a program that is not in sight, and
        // does not say so.
        if (screen == null || !screen.inSight)
            return false;
        try {
            screen.startActivityForResult(intent, request);
            return true;
        } catch (ActivityNotFoundException | SecurityException e) {
            Log.w("quevu", e.toString());
            return false;
        }
    }

    static void closeOther(int request) {
        if (screen != null)
            screen.finishActivity(request);
    }

    /** Something changed in a console, and what. */
    static void refresh(int id, int news) {
        Tab t = find(id);
        if (t == null)
            return;
        if ((news & NEWS_OTHERS) != 0)
            t.picking = false;
        if ((news & NEWS_PLACE) != 0) {
            t.at = origin(id) + top(id);
            t.offset = 0;
            t.end = top(id) + t.rows >= count(id);
        }
        if (id == front) {
            if (screen != null)
                screen.showLines();
        } else if ((news & NEWS_LIVE) != 0 && !t.unseen) {
            t.unseen = true;
            if (screen != null)
                screen.showTabs();
        }
    }

    /** The program ended: first the screen goes, then the process. */
    static void over() {
        ended = true;
        Background.end();
        if (screen != null) {
            screen.finishAndRemoveTask();
            return;
        }
        // There may be one of somebody else, opened from ours, or just the
        // picture in the list of recent programs.
        ActivityManager m = (ActivityManager) context.getSystemService(Context.ACTIVITY_SERVICE);
        for (ActivityManager.AppTask t : m.getAppTasks())
            t.finishAndRemoveTask();
        System.exit(0);
    }

    private static void changed() {
        if (screen != null)
            screen.rebuild();
    }
}
