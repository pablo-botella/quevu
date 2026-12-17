package com.quevu;

import android.app.AlertDialog;
import android.content.DialogInterface;
import android.content.res.ColorStateList;
import android.content.res.TypedArray;
import android.graphics.Color;
import android.os.Build;
import android.text.SpannableString;
import android.text.Spanned;
import android.text.style.ForegroundColorSpan;
import android.view.Menu;
import android.view.MenuItem;
import android.view.View;
import android.widget.PopupMenu;
import java.util.ArrayList;

/**
 * The menu behind the button with three dots: what can be asked of the
 * console in front, and what the program has.
 */
final class Menus {
    private Menus() {
    }

    /**
     * A label without what is for a keyboard: the mark of the letter that
     * chooses it, and the keys after a tab.
     */
    static String words(String label) {
        int tab = label.indexOf('\t');
        String s = tab < 0 ? label : label.substring(0, tab);
        return s.replace("&&", "\u0000").replace("&", "").replace("\u0000", "&");
    }

    private static ArrayList<Core.Item> under(int parent) {
        ArrayList<Core.Item> out = new ArrayList<>();
        for (Core.Item i : Core.items)
            if (i.parent == parent)
                out.add(i);
        return out;
    }

    static boolean any(Core.Tab front) {
        return front != null && front.isConsole() || !under(0).isEmpty();
    }

    static void open(final Screen screen, View button, Core.Tab front) {
        PopupMenu p = new PopupMenu(screen, button);
        Menu m = p.getMenu();
        if (front != null && front.isConsole())
            console(screen, m, front);
        ArrayList<Core.Item> top = under(0);
        // A bar with one menu in it is that menu.
        if (top.size() == 1 && (top.get(0).attrs & Core.MENU_SUBMENU) != 0)
            top = under(top.get(0).id);
        fill(screen, m, top, 0);
        p.show();
    }

    /** The words are the program's: an entry it gave none to is left out. */
    private static void console(final Screen screen, Menu m, final Core.Tab t) {
        entry(m, Core.TEXT_MENU_HOLD, new Runnable() {
            @Override
            public void run() {
                Core.hold(t.id, true);
                screen.showNote();
            }
        });
        entry(m, Core.TEXT_MENU_FIND, new Runnable() {
            @Override
            public void run() {
                screen.openSearch();
            }
        });
        MenuItem time = entry(m, Core.TEXT_MENU_TIME, new Runnable() {
            @Override
            public void run() {
                Core.consoleTime(t.id, !t.time);
            }
        });
        if (time != null)
            time.setCheckable(true).setChecked(t.time);
    }

    private static MenuItem entry(Menu m, int text, final Runnable chosen) {
        String words = Core.wordsOf(text);
        if (words.isEmpty())
            return null;
        MenuItem i = m.add(Menu.NONE, Menu.NONE, Menu.NONE, words);
        i.setOnMenuItemClickListener(new MenuItem.OnMenuItemClickListener() {
            @Override
            public boolean onMenuItemClick(MenuItem item) {
                chosen.run();
                return true;
            }
        });
        return i;
    }

    private static void fill(final Screen screen, Menu m, ArrayList<Core.Item> items, int depth) {
        // A line between entries is the border between two groups.
        int group = 1;
        if (Build.VERSION.SDK_INT >= 28)
            m.setGroupDividerEnabled(true);
        for (final Core.Item i : items) {
            if ((i.attrs & Core.MENU_SEPARATOR) != 0) {
                group++;
                continue;
            }
            boolean on = (i.attrs & Core.MENU_DISABLED) == 0;
            CharSequence title = on ? words(i.label) : dim(screen, words(i.label));
            if ((i.attrs & Core.MENU_SUBMENU) != 0 && depth == 0) {
                Menu sub = m.addSubMenu(group, Menu.NONE, group, title);
                m.getItem(m.size() - 1).setEnabled(on);
                fill(screen, sub, under(i.id), 1);
                continue;
            }
            MenuItem item = m.add(group, Menu.NONE, group, title);
            item.setEnabled(on);
            if ((i.attrs & Core.MENU_CHECKED) != 0)
                item.setCheckable(true).setChecked(true);
            item.setOnMenuItemClickListener(new MenuItem.OnMenuItemClickListener() {
                @Override
                public boolean onMenuItemClick(MenuItem chosen) {
                    choose(screen, i);
                    return true;
                }
            });
        }
    }

    /**
     * A disabled entry, faded. Android 16 draws one like the others: it
     * cannot be chosen, and does not look it.
     */
    private static CharSequence dim(Screen screen, String words) {
        // In the order of their numbers, as the system wants them.
        TypedArray a = screen.getTheme().obtainStyledAttributes(new int[] {android.R.attr.disabledAlpha, android.R.attr.textColorPrimary});
        float alpha = a.getFloat(0, 0.5f);
        ColorStateList colors = a.getColorStateList(1);
        a.recycle();
        if (colors == null)
            return words;
        SpannableString s = new SpannableString(words);
        int on = colors.getDefaultColor();
        int off = colors.getColorForState(new int[] {-android.R.attr.state_enabled}, on);
        // Some themes have one colour for every state: the faded one is made.
        if (off == on)
            off = (Math.round(Color.alpha(on) * alpha) << 24) | (on & 0xffffff);
        s.setSpan(new ForegroundColorSpan(off), 0, s.length(), Spanned.SPAN_INCLUSIVE_EXCLUSIVE);
        return s;
    }

    /** Android has menus two deep: what hangs lower opens as a list. */
    private static void choose(final Screen screen, Core.Item i) {
        if ((i.attrs & Core.MENU_SUBMENU) == 0) {
            Core.menu(i.id);
            return;
        }
        final ArrayList<Core.Item> items = new ArrayList<>();
        for (Core.Item u : under(i.id))
            if ((u.attrs & (Core.MENU_SEPARATOR | Core.MENU_DISABLED)) == 0)
                items.add(u);
        String[] names = new String[items.size()];
        for (int n = 0; n < names.length; n++)
            names[n] = ((items.get(n).attrs & Core.MENU_CHECKED) != 0 ? "✓ " : "") + words(items.get(n).label);
        new AlertDialog.Builder(screen).setTitle(words(i.label))
                .setItems(names, new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface d, int which) {
                        choose(screen, items.get(which));
                    }
                }).show();
    }
}
