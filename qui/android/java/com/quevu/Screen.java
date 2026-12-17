package com.quevu;

import android.app.Activity;
import android.content.res.Configuration;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.os.Build;
import android.os.Bundle;
import android.text.SpannableStringBuilder;
import android.text.Spanned;
import android.text.TextUtils;
import android.text.style.ForegroundColorSpan;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowInsets;
import android.widget.AbsListView;
import android.widget.BaseAdapter;
import android.widget.Button;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.ListView;
import android.widget.ScrollView;
import android.widget.TextView;
import android.window.OnBackInvokedCallback;
import android.window.OnBackInvokedDispatcher;
import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.HashMap;
import java.util.Locale;
import java.util.TimeZone;

/** The screen: it shows what Core holds, and may be made again at any time. */
public final class Screen extends Activity {
    // A console is dark everywhere: the colors programs write in expect it.
    private static final int BACK = 0xff1e1e1e, FORE = 0xffd4d4d4, DIM = 0xff8a8a8a;

    private TextView title;
    private Button menu;
    private LinearLayout row;
    private HorizontalScrollView bar;
    // A console.
    private ListView list;
    private Lines lines;
    private boolean byHand;
    // A table of controls.
    private LinearLayout verbs;
    private HorizontalScrollView verbBar;
    private ScrollView tablePage;
    private LinearLayout table;
    private int tableOf;
    private final HashMap<Integer, Row> rows = new HashMap<>();
    // The strip below.
    private LinearLayout foot;
    private TextView strip;
    private Button toggle;
    // An OnBackInvokedCallback, where there is such a thing.
    private Object back;

    @Override
    protected void onCreate(Bundle state) {
        int night = getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK;
        boolean dark = night == Configuration.UI_MODE_NIGHT_YES;
        if (Build.VERSION.SDK_INT >= 29)
            setTheme(android.R.style.Theme_DeviceDefault_DayNight);
        else
            setTheme(dark ? android.R.style.Theme_DeviceDefault : android.R.style.Theme_DeviceDefault_Light);
        requestWindowFeature(Window.FEATURE_NO_TITLE);
        // What the old screen showed is not restored: it is in Core.
        super.onCreate(null);
        build();
        if (Build.VERSION.SDK_INT >= 30 && !dark)
            lightBars();
        Core.screen = this;
        Core.load(getFilesDir().getPath(), getCacheDir().getPath(), TimeZone.getDefault().getID());
        Background.screenHere(this);
        rebuild();
    }

    @Override
    protected void onDestroy() {
        if (Core.screen == this)
            Background.screenGone();
        if (Core.screen == this)
            Core.screen = null;
        super.onDestroy();
        if (Core.ended)
            System.exit(0);
    }

    @Override
    public void onRequestPermissionsResult(int request, String[] names, int[] results) {
        Background.permission(this, request, results);
    }

    /** Back goes to the first tab, and from there out of the screen. */
    private boolean goBack() {
        if (Core.tabs.isEmpty() || Core.front == Core.tabs.get(0).id)
            return false;
        Core.tabSelect(Core.tabs.get(0).id);
        return true;
    }

    @Override
    @SuppressWarnings("deprecation") // Up to Android 12; what came later is in watchBack.
    public void onBackPressed() {
        // Leaving the screen is not closing the program.
        if (!goBack())
            moveTaskToBack(true);
    }

    /** From Android 13 on, Back is asked for only while there is a use for it. */
    private void watchBack() {
        if (Build.VERSION.SDK_INT < 33)
            return;
        boolean wanted = !Core.tabs.isEmpty() && Core.front != Core.tabs.get(0).id;
        if (wanted && back == null) {
            OnBackInvokedCallback c = new OnBackInvokedCallback() {
                @Override
                public void onBackInvoked() {
                    goBack();
                }
            };
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, c);
            back = c;
        } else if (!wanted && back != null) {
            getOnBackInvokedDispatcher().unregisterOnBackInvokedCallback((OnBackInvokedCallback) back);
            back = null;
        }
    }

    /** Under a light screen the icons of the system have to be dark. */
    @SuppressWarnings("deprecation")
    private void lightBars() {
        getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR
                | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR);
    }

    private int dp(int n) {
        return Math.round(n * getResources().getDisplayMetrics().density);
    }

    private int themed(int attr) {
        TypedValue v = new TypedValue();
        getTheme().resolveAttribute(attr, v, true);
        return v.resourceId != 0 ? getColor(v.resourceId) : v.data;
    }

    private Button flat(String words) {
        Button b = new Button(this, null, android.R.attr.borderlessButtonStyle);
        b.setAllCaps(false);
        b.setText(words);
        b.setMinWidth(dp(48));
        b.setMinimumWidth(dp(48));
        return b;
    }

    private void build() {
        LinearLayout all = new LinearLayout(this);
        all.setOrientation(LinearLayout.VERTICAL);

        LinearLayout head = new LinearLayout(this);
        head.setGravity(Gravity.CENTER_VERTICAL);
        head.setPadding(dp(16), 0, 0, 0);
        title = new TextView(this);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, 18);
        title.setTypeface(null, Typeface.BOLD);
        title.setTextColor(themed(android.R.attr.textColorPrimary));
        title.setSingleLine(true);
        title.setEllipsize(TextUtils.TruncateAt.END);
        head.addView(title, new LinearLayout.LayoutParams(0, -2, 1));
        menu = flat("⋮");
        menu.setTextSize(TypedValue.COMPLEX_UNIT_SP, 22);
        menu.setTextColor(themed(android.R.attr.textColorPrimary));
        menu.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Menus.open(Screen.this, v);
            }
        });
        head.addView(menu, new LinearLayout.LayoutParams(dp(48), dp(48)));
        all.addView(head, new LinearLayout.LayoutParams(-1, dp(48)));

        row = new LinearLayout(this);
        bar = new HorizontalScrollView(this);
        bar.setHorizontalScrollBarEnabled(false);
        bar.addView(row);
        all.addView(bar, new LinearLayout.LayoutParams(-1, -2));

        buildConsole(all);
        buildTable(all);

        foot = new LinearLayout(this);
        foot.setGravity(Gravity.CENTER_VERTICAL);
        foot.setPadding(dp(16), 0, 0, 0);
        strip = new TextView(this);
        strip.setSingleLine(true);
        strip.setEllipsize(TextUtils.TruncateAt.END);
        foot.addView(strip, new LinearLayout.LayoutParams(0, -2, 1));
        toggle = flat("");
        toggle.setTextColor(themed(android.R.attr.textColorPrimary));
        toggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (Core.front != 0)
                    Core.toggle(Core.front);
                showStrip();
            }
        });
        foot.addView(toggle, new LinearLayout.LayoutParams(dp(56), dp(48)));
        all.addView(foot, new LinearLayout.LayoutParams(-1, dp(48)));

        // The screen goes under the bars of the system: what is ours stays
        // clear of them.
        all.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            @SuppressWarnings("deprecation")
            public WindowInsets onApplyWindowInsets(View v, WindowInsets in) {
                if (Build.VERSION.SDK_INT >= 30) {
                    Insets i = in.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout()
                            | WindowInsets.Type.ime());
                    v.setPadding(i.left, i.top, i.right, i.bottom);
                } else {
                    v.setPadding(in.getSystemWindowInsetLeft(), in.getSystemWindowInsetTop(),
                            in.getSystemWindowInsetRight(), in.getSystemWindowInsetBottom());
                }
                return in;
            }
        });
        setContentView(all);
    }

    private void buildConsole(LinearLayout all) {
        lines = new Lines();
        list = new ListView(this);
        list.setDivider(null);
        list.setDividerHeight(0);
        list.setBackgroundColor(BACK);
        list.setSelector(android.R.color.transparent);
        list.setAdapter(lines);
        list.setOnScrollListener(new AbsListView.OnScrollListener() {
            @Override
            public void onScrollStateChanged(AbsListView v, int state) {
                byHand = state != SCROLL_STATE_IDLE;
            }

            @Override
            public void onScroll(AbsListView v, int first, int visible, int total) {
                // Said after every layout too: only then do the lines in sight
                // and the ones the list was given agree.
                keepPlace();
                if (lines.tab == 0 || lines.tab != Core.front || visible == 0)
                    return;
                // Only a finger takes the view away from the live output.
                // Once it is held, the model hears of every move: the list
                // goes on by itself after the finger has left.
                if (!byHand && Core.status(Core.front) == Core.FOLLOWING)
                    return;
                Core.scrolled(Core.front, first, visible);
                showStrip();
            }
        });
        all.addView(list, new LinearLayout.LayoutParams(-1, 0, 1));
    }

    private void buildTable(LinearLayout all) {
        verbs = new LinearLayout(this);
        verbs.setPadding(dp(12), 0, dp(12), 0);
        verbBar = new HorizontalScrollView(this);
        verbBar.setHorizontalScrollBarEnabled(false);
        verbBar.addView(verbs);
        all.addView(verbBar, new LinearLayout.LayoutParams(-1, -2));
        table = new LinearLayout(this);
        table.setOrientation(LinearLayout.VERTICAL);
        tablePage = new ScrollView(this);
        tablePage.addView(table);
        all.addView(tablePage, new LinearLayout.LayoutParams(-1, 0, 1));
    }

    /** Shows everything again, as it is in Core. */
    void rebuild() {
        setTitle(Core.title);
        title.setText(Core.title);
        showMenuButton();
        showTabs();
        watchBack();
        Core.Tab t = Core.find(Core.front);
        boolean console = t != null && t.controls == null;
        list.setVisibility(console ? View.VISIBLE : View.GONE);
        tablePage.setVisibility(console ? View.GONE : View.VISIBLE);
        if (console) {
            verbBar.setVisibility(View.GONE);
            showLines();
        } else {
            showTable(t);
            showStrip();
        }
    }

    void showMenuButton() {
        menu.setVisibility(Menus.any() ? View.VISIBLE : View.INVISIBLE);
    }

    /** The tabs are few, so they are made again. One alone needs no row. */
    void showTabs() {
        int accent = themed(android.R.attr.colorAccent);
        int plain = themed(android.R.attr.textColorSecondary);
        row.removeAllViews();
        bar.setVisibility(Core.tabs.size() > 1 ? View.VISIBLE : View.GONE);
        for (final Core.Tab t : Core.tabs) {
            boolean front = t.id == Core.front;
            final Button b = flat(t.unseen ? t.title + " •" : t.title);
            b.setTextColor(front ? accent : plain);
            b.setTypeface(null, front ? Typeface.BOLD : Typeface.NORMAL);
            b.setPadding(dp(16), 0, dp(16), 0);
            b.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    Core.tabSelect(t.id);
                }
            });
            row.addView(b, new LinearLayout.LayoutParams(-2, dp(44)));
            if (front)
                bar.post(new Runnable() {
                    @Override
                    public void run() {
                        // In sight, if it is not.
                        if (b.getLeft() < bar.getScrollX() || b.getRight() > bar.getScrollX() + bar.getWidth())
                            bar.scrollTo(Math.max(0, b.getLeft() - dp(16)), 0);
                    }
                });
        }
    }

    void showStrip() {
        Core.Tab t = Core.find(Core.front);
        boolean console = t != null && t.controls == null;
        toggle.setVisibility(console ? View.VISIBLE : View.GONE);
        foot.setVisibility(console || t != null && !t.note.isEmpty() ? View.VISIBLE : View.GONE);
        if (!console) {
            strip.setText(t == null ? "" : t.note);
            return;
        }
        int status = Core.status(t.id);
        // The numbers of QUEVU_TEXT_WAITING and the three after it.
        String said = Core.textOf(status + 1);
        // There is little room: while all goes as usual, which the button
        // says already, the program speaks; otherwise the window does.
        strip.setText(status == Core.FOLLOWING && !t.note.isEmpty() ? t.note : said);
        boolean held = status == Core.PAUSED || status == Core.PAUSED_FULL;
        toggle.setText(held ? "▶︎" : "❚❚");
    }

    // ---- a table of controls ----

    private interface Press {
        void on(int verb);
    }

    private void fillVerbs(LinearLayout into, Core.Verbs v, final Press press) {
        into.removeAllViews();
        for (int i = 0; i < v.labels.length; i++) {
            final int id = v.marks[i * 2];
            int attrs = v.marks[i * 2 + 1];
            Button b = new Button(this);
            b.setAllCaps(false);
            b.setText(v.labels[i]); // the box of a checkable one comes in it
            boolean on = (attrs & Core.VERB_DISABLED) == 0;
            b.setEnabled(on);
            b.setAlpha(on ? 1 : 0.6f); // not every theme dims it
            b.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View w) {
                    press.on(id);
                }
            });
            LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-2, dp(48));
            p.rightMargin = dp(8);
            into.addView(b, p);
        }
    }

    /** What a control has on the screen. */
    private final class Row {
        final LinearLayout all = new LinearLayout(Screen.this);
        final Light light = new Light(Screen.this);
        final TextView state = new TextView(Screen.this);
        final LinearLayout buttons = new LinearLayout(Screen.this);
        final HorizontalScrollView buttonBar = new HorizontalScrollView(Screen.this);
        Core.Verbs shown;

        Row(Core.Control c) {
            all.setPadding(dp(16), dp(12), dp(16), dp(4));
            LinearLayout.LayoutParams l = new LinearLayout.LayoutParams(dp(14), dp(14));
            l.topMargin = dp(5);
            l.rightMargin = dp(14);
            all.addView(light, l);
            LinearLayout column = new LinearLayout(Screen.this);
            column.setOrientation(LinearLayout.VERTICAL);
            TextView name = new TextView(Screen.this);
            name.setText(c.name);
            name.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
            name.setTextColor(themed(android.R.attr.textColorPrimary));
            column.addView(name);
            column.addView(state);
            buttonBar.setHorizontalScrollBarEnabled(false);
            buttonBar.addView(buttons);
            column.addView(buttonBar);
            all.addView(column, new LinearLayout.LayoutParams(0, -2, 1));
            show(c);
        }

        void show(final Core.Control c) {
            light.set(c.rgb, c.light);
            if (!c.state.contentEquals(state.getText()))
                state.setText(c.state);
            state.setVisibility(c.state.isEmpty() ? View.GONE : View.VISIBLE);
            if (shown == c.verbs)
                return;
            shown = c.verbs;
            buttonBar.setVisibility(c.verbs.labels.length == 0 ? View.GONE : View.VISIBLE);
            fillVerbs(buttons, c.verbs, new Press() {
                @Override
                public void on(int verb) {
                    Core.controlVerb(c.id, verb);
                }
            });
        }
    }

    private void showTable(final Core.Tab t) {
        rows.clear();
        table.removeAllViews();
        verbBar.setVisibility(t == null || t.verbs.labels.length == 0 ? View.GONE : View.VISIBLE);
        if (t == null)
            return;
        fillVerbs(verbs, t.verbs, new Press() {
            @Override
            public void on(int verb) {
                Core.tabVerb(t.id, verb);
            }
        });
        for (Core.Control c : t.controls) {
            Row r = new Row(c);
            rows.put(c.id, r);
            table.addView(r.all, new LinearLayout.LayoutParams(-1, -2));
        }
        if (tableOf != t.id)
            tablePage.scrollTo(0, 0);
        tableOf = t.id;
    }

    void showControl(Core.Control c) {
        Row r = rows.get(c.id);
        if (r != null)
            r.show(c);
    }

    // ---- a console ----

    /** Remembers which line is the first in sight. */
    private void keepPlace() {
        Core.Tab t = Core.find(lines.tab);
        View top = list.getChildAt(0);
        if (t == null || top == null)
            return;
        t.at = lines.origin + list.getFirstVisiblePosition();
        t.offset = top.getTop() - list.getPaddingTop();
    }

    /** Takes the lines as they are now, and leaves the view on its text. */
    void showLines() {
        int tab = Core.front;
        Core.Tab t = Core.find(tab);
        if (t == null || t.controls != null)
            return;
        lines.tab = tab;
        lines.time = t.time;
        lines.count = Core.count(tab);
        lines.origin = Core.origin(tab);
        lines.notifyDataSetChanged();
        showStrip();
        if (lines.count == 0)
            return;
        if (Core.status(tab) == Core.FOLLOWING)
            list.setSelection(lines.count - 1);
        else
            list.setSelectionFromTop((int) Math.max(0, Math.min(t.at - lines.origin, lines.count - 1)), t.offset);
    }

    private final class Lines extends BaseAdapter {
        // A phone is narrow: the thousandths of a second stay out.
        private final SimpleDateFormat clock = new SimpleDateFormat("HH:mm:ss ", Locale.ROOT);
        int tab;
        boolean time;
        int count;
        long origin;

        @Override
        public int getCount() {
            return count;
        }

        @Override
        public Object getItem(int i) {
            return null;
        }

        @Override
        public long getItemId(int i) {
            return origin + i;
        }

        @Override
        public boolean hasStableIds() {
            return true;
        }

        @Override
        public boolean isEnabled(int i) {
            return false;
        }

        @Override
        public View getView(int i, View old, ViewGroup parent) {
            TextView v = (TextView) old;
            if (v == null) {
                v = new TextView(Screen.this);
                v.setTypeface(Typeface.MONOSPACE);
                v.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
                v.setTextColor(FORE);
                v.setPadding(dp(12), dp(1), dp(12), dp(1));
            }
            String s = Core.line(tab, i);
            int[] spans = Core.spans(tab, i);
            long at = time ? Core.time(tab, i) : 0;
            if (spans == null && at == 0) {
                v.setText(s);
                return v;
            }
            SpannableStringBuilder out = new SpannableStringBuilder();
            if (at != 0)
                color(out.append(clock.format(new Date(at))), 0, out.length(), DIM);
            int start = out.length();
            out.append(s);
            for (int n = 0; spans != null && n + 2 < spans.length; n += 3) {
                int from = Math.min(spans[n], s.length()), to = Math.min(from + spans[n + 1], s.length());
                color(out, start + from, start + to, 0xff000000 | spans[n + 2]);
            }
            v.setText(out);
            return v;
        }

        private void color(SpannableStringBuilder s, int from, int to, int rgb) {
            s.setSpan(new ForegroundColorSpan(rgb), from, to, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        }
    }
}
