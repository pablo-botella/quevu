package com.quevu;

import java.util.ArrayList;
import java.util.Arrays;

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

    static final class Tab {
        int id;
        int weight;
        String title;
        String note = "";
        boolean unseen;
        // A console.
        boolean time;
        // Where its view is: the first line in sight, by a number that stays
        // with the line, and how far up it is. Each new screen begins here.
        long at;
        int offset;
        // A table of controls; null in a console.
        ArrayList<Control> controls;
        Verbs verbs = Verbs.NONE;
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

    private static boolean loaded;

    static void load(String files, String cache, String zone) {
        if (loaded)
            return;
        loaded = true;
        System.loadLibrary("quevu");
        Background.load();
        start(files, cache, zone);
    }

    // In qv_win_android.c.
    static native void start(String files, String cache, String zone);
    static native int count(int tab);
    static native long origin(int tab);
    static native int status(int tab);
    static native String line(int tab, int i);
    static native int[] spans(int tab, int i);
    static native long time(int tab, int i);
    static native void scrolled(int tab, int first, int rows);
    static native void toggle(int tab);
    static native void controlVerb(int control, int verb);
    static native void tabVerb(int tab, int verb);
    static native void menu(int item);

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

    // Called from qv_win_android.c.

    static void open(String name) {
        title = name;
        changed();
    }

    static void close() {
        tabs.clear();
        items.clear();
        front = 0;
        changed();
    }

    static void show(boolean visible) {
        // Away it goes; coming back is for the user to decide: Android
        // lets no program bring itself to the front.
        if (!visible && screen != null)
            screen.moveTaskToBack(true);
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
        if (front == 0)
            front = id;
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
            refresh(id);
        }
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

    static void tabSelect(int id) {
        Tab t = find(id);
        if (t != null) {
            front = id;
            t.unseen = false;
            changed();
        }
    }

    static void tabRemove(int id) {
        Tab t = find(id);
        if (t == null)
            return;
        int at = tabs.indexOf(t);
        tabs.remove(at);
        if (front == id)
            front = tabs.isEmpty() ? 0 : tabs.get(Math.min(at, tabs.size() - 1)).id;
        changed();
    }

    static void tabNote(int id, String note) {
        Tab t = find(id);
        if (t != null) {
            t.note = note;
            if (screen != null && id == front)
                screen.showStrip();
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
                screen.showStrip();
        }
    }

    /** The lines of a console changed. */
    static void refresh(int id) {
        if (id == front) {
            if (screen != null)
                screen.showLines();
            return;
        }
        Tab t = find(id);
        if (t != null && !t.unseen && status(id) == FOLLOWING) {
            t.unseen = true;
            if (screen != null)
                screen.showTabs();
        }
    }

    /** The program ended: first the screen goes, then the process. */
    static void over() {
        ended = true;
        Background.end();
        if (screen != null)
            screen.finishAndRemoveTask();
        else
            System.exit(0);
    }

    private static void changed() {
        if (screen != null)
            screen.rebuild();
    }
}
