package com.quevu;

import android.app.Activity;
import android.content.res.Configuration;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.os.Build;
import android.os.Bundle;
import android.text.SpannableString;
import android.text.Spanned;
import android.text.style.ForegroundColorSpan;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.widget.AbsListView;
import android.widget.BaseAdapter;
import android.widget.Button;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.ListView;
import android.widget.TextView;
import java.util.TimeZone;

/** The screen: it shows what Core holds, and may be made again at any time. */
public final class Screen extends Activity {
    // A console is dark everywhere: the colors programs write in expect it.
    private static final int BACK = 0xff1e1e1e, FORE = 0xffd4d4d4;

    private LinearLayout row;
    private HorizontalScrollView bar;
    private ListView list;
    private Lines lines;
    private TextView strip;
    private Button toggle;
    private boolean byHand;

    @Override
    protected void onCreate(Bundle state) {
        if (Build.VERSION.SDK_INT >= 29) {
            setTheme(android.R.style.Theme_DeviceDefault_DayNight);
        } else {
            int night = getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK;
            setTheme(night == Configuration.UI_MODE_NIGHT_YES ? android.R.style.Theme_DeviceDefault
                    : android.R.style.Theme_DeviceDefault_Light);
        }
        // What the old screen showed is not restored: it is in Core.
        super.onCreate(null);
        build();
        Core.screen = this;
        Core.load(getFilesDir().getPath(), getCacheDir().getPath(), TimeZone.getDefault().getID());
        rebuild();
    }

    @Override
    protected void onDestroy() {
        if (Core.screen == this)
            Core.screen = null;
        super.onDestroy();
        if (Core.ended)
            System.exit(0);
    }

    @Override
    @SuppressWarnings("deprecation") // Android 13 and later do this by themselves.
    public void onBackPressed() {
        // Leaving the screen is not closing the program.
        moveTaskToBack(true);
    }

    @SuppressWarnings("deprecation") // What came after it does not reach the buttons below.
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

    private void build() {
        LinearLayout all = new LinearLayout(this);
        all.setOrientation(LinearLayout.VERTICAL);

        row = new LinearLayout(this);
        bar = new HorizontalScrollView(this);
        bar.setHorizontalScrollBarEnabled(false);
        bar.addView(row);
        all.addView(bar, new LinearLayout.LayoutParams(-1, -2));

        lines = new Lines();
        list = new ListView(this);
        list.setDivider(null);
        list.setDividerHeight(0);
        list.setBackgroundColor(BACK);
        list.setSelector(android.R.color.transparent);
        list.setFastScrollEnabled(false);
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
                if (Core.front == 0 || visible == 0)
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

        LinearLayout foot = new LinearLayout(this);
        foot.setGravity(Gravity.CENTER_VERTICAL);
        foot.setPadding(dp(12), 0, dp(4), 0);
        strip = new TextView(this);
        strip.setMaxLines(2);
        foot.addView(strip, new LinearLayout.LayoutParams(0, -2, 1));
        toggle = new Button(this, null, android.R.attr.borderlessButtonStyle);
        toggle.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (Core.front != 0)
                    Core.toggle(Core.front);
                showStrip();
            }
        });
        foot.addView(toggle, new LinearLayout.LayoutParams(dp(64), dp(48)));
        all.addView(foot, new LinearLayout.LayoutParams(-1, -2));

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
        // Under a light screen the icons of the system have to be dark.
        int night = getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK;
        if (Build.VERSION.SDK_INT >= 30 && night != Configuration.UI_MODE_NIGHT_YES)
            lightBars();
    }

    /** The tabs changed: they are few, so they are made again. */
    void rebuild() {
        setTitle(Core.title);
        int accent = themed(android.R.attr.colorAccent);
        int plain = themed(android.R.attr.textColorSecondary);
        row.removeAllViews();
        for (final Core.Tab t : Core.tabs) {
            Button b = new Button(this, null, android.R.attr.borderlessButtonStyle);
            boolean front = t.id == Core.front;
            b.setAllCaps(false);
            b.setText(t.unseen ? t.title + " •" : t.title);
            b.setTextColor(front ? accent : plain);
            b.setTypeface(null, front ? Typeface.BOLD : Typeface.NORMAL);
            b.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View v) {
                    Core.tabSelect(t.id);
                }
            });
            row.addView(b, new LinearLayout.LayoutParams(-2, dp(48)));
        }
        bar.setVisibility(Core.tabs.isEmpty() ? View.GONE : View.VISIBLE);
        showLines();
    }

    void showStrip() {
        Core.Tab t = Core.find(Core.front);
        toggle.setVisibility(t == null ? View.INVISIBLE : View.VISIBLE);
        if (t == null) {
            strip.setText("");
            return;
        }
        int status = Core.status(t.id);
        // The numbers of QUEVU_TEXT_WAITING and the three after it.
        String said = Core.textOf(status + 1);
        strip.setText(t.note.isEmpty() ? said : said.isEmpty() ? t.note : said + "  |  " + t.note);
        boolean held = status == Core.PAUSED || status == Core.PAUSED_FULL;
        toggle.setText(held ? "▶" : "❚❚");
    }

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
        lines.tab = tab;
        lines.count = tab == 0 ? 0 : Core.count(tab);
        lines.origin = tab == 0 ? 0 : Core.origin(tab);
        lines.notifyDataSetChanged();
        showStrip();
        if (t == null || lines.count == 0)
            return;
        if (Core.status(tab) == Core.FOLLOWING)
            list.setSelection(lines.count - 1);
        else
            list.setSelectionFromTop((int) Math.max(0, Math.min(t.at - lines.origin, lines.count - 1)), t.offset);
    }

    private final class Lines extends BaseAdapter {
        int tab;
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
            if (spans == null) {
                v.setText(s);
                return v;
            }
            SpannableString colored = new SpannableString(s);
            for (int n = 0; n + 2 < spans.length; n += 3) {
                int from = Math.min(spans[n], s.length()), to = Math.min(from + spans[n + 1], s.length());
                colored.setSpan(new ForegroundColorSpan(0xff000000 | spans[n + 2]), from, to,
                        Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
            }
            v.setText(colored);
            return v;
        }
    }
}
