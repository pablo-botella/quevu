package com.quevu;

import java.util.ArrayList;

/**
 * The window, apart from any screen: what qv_win_android.c tells it stays
 * here, and the screen of the moment, if there is one, is told too. All of
 * it on the main thread.
 */
final class Core {
    static final int WAITING = 0, FOLLOWING = 1, PAUSED = 2, PAUSED_FULL = 3;

    static final class Tab {
        int id;
        int weight;
        String title;
        String note = "";
        boolean unseen;
        // Where its view is: the first line in sight, by a number that stays
        // with the line, and how far up it is. Each new screen begins here.
        long at;
        int offset;
    }

    static final ArrayList<Tab> tabs = new ArrayList<>();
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
        start(files, cache, zone);
    }

    // In qv_win_android.c.
    static native void start(String files, String cache, String zone);
    static native int count(int tab);
    static native long origin(int tab);
    static native int status(int tab);
    static native String line(int tab, int i);
    static native int[] spans(int tab, int i);
    static native void scrolled(int tab, int first, int rows);
    static native void toggle(int tab);
    static native void closeAsked();

    static Tab find(int id) {
        for (Tab t : tabs)
            if (t.id == id)
                return t;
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
        front = 0;
        changed();
    }

    static void consoleAdd(int id, String name, int weight) {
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
            changed();
        }
    }

    /** The program ended: first the screen goes, then the process. */
    static void over() {
        ended = true;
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
