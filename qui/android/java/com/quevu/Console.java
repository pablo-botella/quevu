package com.quevu;

import android.app.AlertDialog;
import android.app.DatePickerDialog;
import android.app.Dialog;
import android.app.TimePickerDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.DialogInterface;
import android.graphics.Typeface;
import android.text.Editable;
import android.text.InputType;
import android.text.SpannableStringBuilder;
import android.text.Spanned;
import android.text.TextUtils;
import android.text.TextWatcher;
import android.text.format.DateFormat;
import android.text.style.ForegroundColorSpan;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.inputmethod.EditorInfo;
import android.widget.AbsListView;
import android.widget.AdapterView;
import android.widget.BaseAdapter;
import android.widget.Button;
import android.widget.DatePicker;
import android.widget.EditText;
import android.widget.ImageButton;
import android.widget.LinearLayout;
import android.widget.ListView;
import android.widget.TextView;
import android.widget.TimePicker;
import java.text.SimpleDateFormat;
import java.util.Calendar;
import java.util.Date;
import java.util.Locale;

/**
 * The page of a console: its lines, the search, and a strip that says how
 * things are. All the consoles share it; what belongs to each one is in
 * its Core.Tab.
 */
final class Console {
    // It is dark everywhere: the colors programs write in expect it.
    private static final int BACK = 0xff1e1e1e, FORE = 0xffd4d4d4, DIM = 0xff8a8a8a;
    private static final int MARKED = 0xff514810, PICKED = 0xff264f78, ON_PICKED = 0xffffffff;

    final LinearLayout all;
    private final Screen screen;
    private final Page list;
    private final Lines lines = new Lines();
    private boolean byHand;
    // The search: a box, and a range of time that folds out.
    private final LinearLayout search;
    private final EditText box;
    private final ImageButton older, newer, clock;
    private final LinearLayout range;
    private final Button from, to;
    // The strip, and what takes its place while lines are being picked.
    private final LinearLayout foot;
    private final TextView strip;
    private final Button history;
    private final ImageButton seek, toggle;
    private final LinearLayout picked;
    private final Button copy;
    private Dialog open;
    private Core.Tab tab;

    Console(Screen s) {
        screen = s;
        all = new LinearLayout(s);
        all.setOrientation(LinearLayout.VERTICAL);

        list = new Page();
        list.setDivider(null);
        list.setDividerHeight(0);
        list.setBackgroundColor(BACK);
        list.setSelector(android.R.color.transparent);
        list.setAdapter(lines);
        list.setOnScrollListener(new Scroll());
        list.setOnGenericMotionListener(new View.OnGenericMotionListener() {
            @Override
            public boolean onGenericMotion(View v, MotionEvent e) {
                // The wheel of a mouse takes it away from there as well.
                if (tab != null && e.getAction() == MotionEvent.ACTION_SCROLL
                        && e.getAxisValue(MotionEvent.AXIS_VSCROLL) > 0)
                    Core.hold(tab.id, false);
                return false;
            }
        });
        list.setOnItemLongClickListener(new AdapterView.OnItemLongClickListener() {
            @Override
            public boolean onItemLongClick(AdapterView<?> l, View v, int i, long line) {
                if (tab == null)
                    return false;
                // The text has to hold still.
                Core.hold(tab.id, false);
                if (!tab.picking)
                    tab.anchor = line;
                tab.picking = true;
                tab.caret = line;
                showLines();
                return true;
            }
        });
        list.setOnItemClickListener(new AdapterView.OnItemClickListener() {
            @Override
            public void onItemClick(AdapterView<?> l, View v, int i, long line) {
                if (tab == null || !tab.picking)
                    return;
                tab.caret = line;
                showLines();
            }
        });
        all.addView(list, new LinearLayout.LayoutParams(-1, 0, 1));

        range = bar();
        from = moment(true);
        to = moment(false);
        range.addView(from, new LinearLayout.LayoutParams(0, -2, 1));
        range.addView(to, new LinearLayout.LayoutParams(0, -2, 1));
        all.addView(range);

        search = bar();
        box = new EditText(s);
        box.setSingleLine(true);
        box.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
        box.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        box.setImeOptions(EditorInfo.IME_ACTION_SEARCH | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        box.addTextChangedListener(new TextWatcher() {
            @Override
            public void beforeTextChanged(CharSequence t, int start, int count, int after) {
            }

            @Override
            public void onTextChanged(CharSequence t, int start, int before, int count) {
            }

            @Override
            public void afterTextChanged(Editable t) {
                if (tab != null)
                    tab.query = t.toString();
            }
        });
        box.setOnEditorActionListener(new TextView.OnEditorActionListener() {
            @Override
            public boolean onEditorAction(TextView v, int action, KeyEvent e) {
                // The Enter of a keyboard with keys comes twice: down and up.
                if (e == null || e.getAction() == KeyEvent.ACTION_DOWN)
                    find(e != null && e.isShiftPressed());
                return true;
            }
        });
        search.addView(box, new LinearLayout.LayoutParams(0, -2, 1));
        older = sign(Glyph.OLDER, new Runnable() {
            @Override
            public void run() {
                find(false);
            }
        });
        newer = sign(Glyph.NEWER, new Runnable() {
            @Override
            public void run() {
                find(true);
            }
        });
        clock = sign(Glyph.CLOCK, new Runnable() {
            @Override
            public void run() {
                tab.rangeOpen = !tab.rangeOpen;
                showSearch();
            }
        });
        search.addView(older, square());
        search.addView(newer, square());
        search.addView(clock, square());
        all.addView(search);

        foot = bar();
        strip = new TextView(s);
        strip.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        strip.setMaxLines(3);
        strip.setEllipsize(TextUtils.TruncateAt.END);
        foot.addView(strip, new LinearLayout.LayoutParams(0, -2, 1));
        history = s.flat("");
        history.setTextColor(s.themed(android.R.attr.colorAccent));
        history.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                int again = Core.history(tab.id);
                if (again != 0)
                    find(again == 2);
                showStrip();
            }
        });
        foot.addView(history, new LinearLayout.LayoutParams(-2, s.dp(48)));
        seek = sign(Glyph.FIND, new Runnable() {
            @Override
            public void run() {
                if (tab.searching)
                    closeSearch();
                else
                    openSearch();
            }
        });
        toggle = sign(Glyph.HOLD, new Runnable() {
            @Override
            public void run() {
                Core.hold(tab.id, true);
                showStrip();
            }
        });
        foot.addView(seek, square());
        foot.addView(toggle, square());
        all.addView(foot);

        picked = bar();
        copy = s.flat("");
        copy.setTextColor(s.themed(android.R.attr.colorAccent));
        copy.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                copy();
            }
        });
        picked.addView(copy, new LinearLayout.LayoutParams(-2, s.dp(48)));
        Button every = s.flat(s.getString(android.R.string.selectAll));
        every.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                pickAll();
            }
        });
        picked.addView(every, new LinearLayout.LayoutParams(-2, s.dp(48)));
        picked.addView(new View(s), new LinearLayout.LayoutParams(0, 1, 1));
        ImageButton no = sign(Glyph.CLOSE, new Runnable() {
            @Override
            public void run() {
                back();
            }
        });
        no.setContentDescription(s.getString(android.R.string.cancel));
        picked.addView(no, square());
        all.addView(picked);
    }

    private LinearLayout bar() {
        LinearLayout b = new LinearLayout(screen);
        b.setGravity(Gravity.CENTER_VERTICAL);
        b.setMinimumHeight(screen.dp(48));
        b.setPadding(screen.dp(12), 0, 0, 0);
        return b;
    }

    private LinearLayout.LayoutParams square() {
        return new LinearLayout.LayoutParams(screen.dp(48), screen.dp(48));
    }

    private ImageButton sign(int what, final Runnable press) {
        ImageButton b = new ImageButton(screen, null, android.R.attr.borderlessButtonStyle);
        b.setImageDrawable(glyph(what));
        b.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (tab != null)
                    press.run();
            }
        });
        return b;
    }

    private Glyph glyph(int what) {
        return new Glyph(what, screen.dp(24), screen.themed(android.R.attr.textColorPrimary));
    }

    // ---- what it shows ----

    /** The console of a tab, from now on; null for none. */
    void show(Core.Tab t) {
        boolean other = t != tab;
        if (other && open != null)
            open.dismiss();
        tab = t;
        if (t == null)
            return;
        if (other) {
            box.setText(t.query);
            box.setSelection(t.query.length());
        }
        showTexts();
        showLines();
    }

    /** The words of the program. */
    void showTexts() {
        if (tab == null)
            return;
        box.setHint(Core.textOf(Core.TEXT_FIND_CUE));
        older.setContentDescription(Core.wordsOf(Core.TEXT_MENU_FIND_OLDER));
        newer.setContentDescription(Core.wordsOf(Core.TEXT_MENU_FIND_NEWER));
        clock.setContentDescription(Core.textOf(Core.TEXT_FROM) + " - " + Core.textOf(Core.TEXT_TO));
        seek.setContentDescription(Core.wordsOf(Core.TEXT_MENU_FIND));
        toggle.setContentDescription(Core.wordsOf(Core.TEXT_MENU_HOLD));
        history.setText(Core.textOf(Core.TEXT_HISTORY));
        showSearch();
        showStrip();
    }

    private void showSearch() {
        if (tab.rangeOpen)
            clock.setColorFilter(screen.themed(android.R.attr.colorAccent));
        else
            clock.clearColorFilter();
        search.setVisibility(tab.searching ? View.VISIBLE : View.GONE);
        range.setVisibility(tab.searching && tab.rangeOpen ? View.VISIBLE : View.GONE);
        from.setText(written(Core.TEXT_FROM, tab.since));
        to.setText(written(Core.TEXT_TO, tab.until));
    }

    void showStrip() {
        if (tab == null)
            return;
        picked.setVisibility(tab.picking ? View.VISIBLE : View.GONE);
        foot.setVisibility(tab.picking ? View.GONE : View.VISIBLE);
        if (tab.picking) {
            copy.setText(Core.wordsOf(Core.TEXT_MENU_COPY) + " (" + (Math.abs(tab.caret - tab.anchor) + 1) + ")");
            return;
        }
        int status = Core.status(tab.id);
        boolean offered = Core.offered(tab.id), following = status == Core.FOLLOWING;
        String said = Core.searched(tab.id);
        if (said == null && offered)
            said = Core.textOf(Core.TEXT_HISTORY_OFFER);
        if (said == null) {
            // The numbers of QUEVU_TEXT_WAITING and the three after it. While
            // all goes as usual, which the button says already, it is the
            // program that speaks.
            said = Core.textOf(status + 1);
            if (!tab.note.isEmpty())
                said = following || said.isEmpty() ? tab.note : said + "\n" + tab.note;
        }
        if (!said.contentEquals(strip.getText()))
            strip.setText(said);
        history.setVisibility(offered ? View.VISIBLE : View.GONE);
        boolean held = status == Core.PAUSED || status == Core.PAUSED_FULL;
        if (toggle.getTag() == null || (boolean) toggle.getTag() != held) {
            toggle.setTag(held);
            toggle.setImageDrawable(glyph(held ? Glyph.PLAY : Glyph.HOLD));
        }
    }

    /** Takes the lines as they are now, and leaves the view on its text. */
    void showLines() {
        if (tab == null)
            return;
        lines.take(tab);
        showStrip();
        showPlace();
    }

    private void showPlace() {
        showPlace(false);
    }

    /*
     * A list made smaller keeps its last line in sight if it had it: the
     * strip under it grows with what it says, and a keyboard comes. Only
     * then: a held view does not move for new lines.
     */
    private void showPlace(boolean resized) {
        if (lines.count == 0)
            return;
        if (Core.status(tab.id) == Core.FOLLOWING || resized && tab.end)
            list.setSelection(lines.count - 1);
        else
            list.setSelectionFromTop((int) Math.max(0, Math.min(tab.at - lines.origin, lines.count - 1)), tab.offset);
    }

    private final class Page extends ListView {
        Page() {
            super(screen);
        }

        /*
         * A list that changes size, because the keyboard comes or goes, keeps
         * the line it has at the top, which may not yet be the one it was
         * asked for. And one that follows keeps the last line in sight.
         */
        @Override
        protected void onSizeChanged(int w, int h, int oldW, int oldH) {
            super.onSizeChanged(w, h, oldW, oldH);
            if (tab != null && lines.of == tab)
                showPlace(true);
        }
    }

    private final class Scroll implements AbsListView.OnScrollListener {
        @Override
        public void onScrollStateChanged(AbsListView v, int state) {
            byHand = state != SCROLL_STATE_IDLE;
        }

        @Override
        public void onScroll(AbsListView v, int first, int visible, int total) {
            // Said after every layout too: only then do the lines in sight
            // and the ones the list was given agree.
            View top = list.getChildAt(0);
            if (tab == null || lines.of != tab || top == null || visible == 0)
                return;
            tab.at = lines.origin + first;
            tab.offset = top.getTop() - list.getPaddingTop();
            // The model counts the lines wholly in sight: one cut by an
            // edge is not, or a line it brings to the end is left half out.
            int whole = first, rows = visible;
            if (tab.offset < 0) {
                whole++;
                rows--;
            }
            View last = list.getChildAt(list.getChildCount() - 1);
            boolean cut = last.getBottom() > list.getHeight() - list.getPaddingBottom();
            if (rows > 1 && cut)
                rows--;
            tab.end = !cut && first + visible >= lines.count;
            tab.rows = Math.max(rows, 1);
            Core.rows(tab.id, tab.rows);
            // Where there is no finger, but a mouse, the list has a line
            // selected and goes back to it: it has to be one in sight.
            int selected = list.getSelectedItemPosition();
            if (selected >= 0 && (selected < first || selected >= first + visible))
                list.setSelectionFromTop(first, tab.offset);
            // Only a finger takes the view away from the live output. Once it
            // is held, the model hears of every move: the list goes on by
            // itself after the finger has left.
            if (!byHand && Core.status(tab.id) == Core.FOLLOWING)
                return;
            Core.scrolled(tab.id, Math.min(whole, lines.count - 1));
            showStrip();
        }
    }

    /** Some lines up or down, for a key. Returns false if there are no more. */
    private boolean move(int by) {
        int first = list.getFirstVisiblePosition();
        int to = Math.max(0, Math.min(first + by, lines.count - list.getChildCount()));
        if (to == first)
            return false;
        Core.hold(tab.id, false);
        tab.at = lines.origin + to;
        tab.offset = 0;
        Core.scrolled(tab.id, to);
        showLines();
        return true;
    }

    private final class Lines extends BaseAdapter {
        // A phone is narrow: the thousandths of a second stay out.
        private final SimpleDateFormat time = new SimpleDateFormat("HH:mm:ss ", Locale.ROOT);
        Core.Tab of;
        int count;
        long origin;

        void take(Core.Tab t) {
            of = t;
            count = Core.count(t.id);
            origin = Core.origin(t.id);
            notifyDataSetChanged();
        }

        @Override
        public int getCount() {
            return count;
        }

        @Override
        public Object getItem(int i) {
            return null;
        }

        /** A number that stays with the line. */
        @Override
        public long getItemId(int i) {
            return origin + i;
        }

        @Override
        public boolean hasStableIds() {
            return true;
        }

        @Override
        public View getView(int i, View old, ViewGroup parent) {
            TextView v = (TextView) old;
            if (v == null) {
                v = new TextView(screen);
                v.setTypeface(Typeface.MONOSPACE);
                v.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
                v.setPadding(screen.dp(12), screen.dp(1), screen.dp(12), screen.dp(1));
            }
            long line = origin + i;
            boolean chosen = of.picking && line >= Math.min(of.anchor, of.caret) && line <= Math.max(of.anchor, of.caret);
            String s = Core.line(of.id, i);
            int[] spans = chosen ? null : Core.spans(of.id, i);
            long at = of.time ? Core.time(of.id, i) : 0;
            v.setTextColor(chosen ? ON_PICKED : FORE);
            v.setBackgroundColor(chosen ? PICKED : Core.marked(of.id, i) ? MARKED : 0);
            if (spans == null && at == 0) {
                v.setText(s);
                return v;
            }
            SpannableStringBuilder out = new SpannableStringBuilder();
            if (at != 0)
                color(out.append(time.format(new Date(at))), 0, out.length(), DIM);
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

    // ---- picking lines ----

    private void pickAll() {
        if (tab == null || lines.count == 0)
            return;
        Core.hold(tab.id, false);
        tab.picking = true;
        tab.anchor = lines.origin;
        tab.caret = lines.origin + lines.count - 1;
        showLines();
    }

    /** The text of the lines, without the time, which is not part of it. */
    private void copy() {
        StringBuilder s = new StringBuilder();
        long first = Math.max(lines.origin, Math.min(tab.anchor, tab.caret));
        long last = Math.min(lines.origin + lines.count - 1, Math.max(tab.anchor, tab.caret));
        for (long l = first; l <= last; l++) {
            if (l > first)
                s.append('\n');
            s.append(Core.line(tab.id, (int) (l - lines.origin)));
        }
        try {
            screen.getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText(tab.title, s));
        } catch (RuntimeException e) {
            // There is a limit, of about a million letters, and it is not
            // for the window to say what is left out.
            new AlertDialog.Builder(screen).setMessage(e.getLocalizedMessage()).setPositiveButton(android.R.string.ok, null)
                    .show();
            return;
        }
        tab.picking = false;
        showLines();
    }

    // ---- the search ----

    void openSearch() {
        if (tab == null)
            return;
        tab.searching = true;
        showSearch();
        box.selectAll();
        screen.showKeyboard(box);
    }

    private void closeSearch() {
        tab.searching = false;
        Core.searchOver(tab.id);
        screen.hideKeyboard();
        list.requestFocus();
        showSearch();
        showLines();
    }

    private void find(boolean towardsNewer) {
        if (tab.query.trim().isEmpty()) {
            openSearch();
            return;
        }
        // The range counts only while it is in sight: a limit nobody can see
        // must not narrow a search behind the user's back. A moment is a
        // whole minute, and all of it is inside.
        boolean ranged = tab.searching && tab.rangeOpen;
        long since = ranged && tab.since != 0 ? tab.since * 1000000 : 0;
        long until = ranged && tab.until != 0 ? (tab.until + 60000) * 1000000 - 1 : 0;
        String looking = Core.textOf(Core.TEXT_LOOKING);
        int at = looking.indexOf("%s");
        if (at >= 0)
            looking = looking.substring(0, at) + tab.query + looking.substring(at + 2);
        Core.find(tab.id, tab.query, towardsNewer, since, until, looking);
        screen.hideKeyboard();
        showStrip();
    }

    private static String written(int label, long moment) {
        return Core.textOf(label) + ": "
                + (moment == 0 ? "—" : new SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.ROOT).format(new Date(moment)));
    }

    /** One end of the range: a day, and then an hour. */
    private Button moment(final boolean start) {
        Button b = screen.flat("");
        b.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        b.setPadding(0, 0, 0, 0);
        b.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                if (tab != null)
                    ask(start);
            }
        });
        return b;
    }

    private void set(boolean start, long moment) {
        if (start)
            tab.since = moment;
        else
            tab.until = moment;
        showSearch();
    }

    private void ask(final boolean start) {
        final Calendar c = Calendar.getInstance();
        long now = start ? tab.since : tab.until;
        if (now != 0)
            c.setTimeInMillis(now);
        DatePickerDialog day = new DatePickerDialog(screen, new DatePickerDialog.OnDateSetListener() {
            @Override
            public void onDateSet(DatePicker v, int year, int month, int d) {
                c.set(year, month, d);
                open = new TimePickerDialog(screen, new TimePickerDialog.OnTimeSetListener() {
                    @Override
                    public void onTimeSet(TimePicker w, int hour, int minute) {
                        c.set(Calendar.HOUR_OF_DAY, hour);
                        c.set(Calendar.MINUTE, minute);
                        c.set(Calendar.SECOND, 0);
                        c.set(Calendar.MILLISECOND, 0);
                        set(start, c.getTimeInMillis());
                    }
                }, c.get(Calendar.HOUR_OF_DAY), c.get(Calendar.MINUTE), DateFormat.is24HourFormat(screen));
                open.show();
            }
        }, c.get(Calendar.YEAR), c.get(Calendar.MONTH), c.get(Calendar.DAY_OF_MONTH));
        if (now != 0)
            day.setButton(DialogInterface.BUTTON_NEUTRAL, "✕", new DialogInterface.OnClickListener() {
                @Override
                public void onClick(DialogInterface d, int which) {
                    set(start, 0);
                }
            });
        open = day;
        day.show();
    }

    // ---- keys ----

    /** Back, or Escape: one thing less on the screen. Returns false if there is nothing to take away. */
    boolean back() {
        if (tab == null)
            return false;
        if (tab.picking) {
            tab.picking = false;
            showLines();
            return true;
        }
        if (tab.searching) {
            closeSearch();
            return true;
        }
        return false;
    }

    /** The keys of the other systems, for whoever has a keyboard. */
    boolean key(int code, KeyEvent e) {
        boolean ctrl = e.isCtrlPressed();
        if (tab == null)
            return false;
        if (code == KeyEvent.KEYCODE_F3) {
            find(e.isShiftPressed());
            return true;
        }
        if (code == KeyEvent.KEYCODE_F && ctrl) {
            openSearch();
            return true;
        }
        if (code == KeyEvent.KEYCODE_ESCAPE)
            return back();
        if (box.hasFocus())
            return false;
        if (code == KeyEvent.KEYCODE_A && ctrl) {
            pickAll();
            return true;
        }
        if (code == KeyEvent.KEYCODE_C && ctrl && tab.picking) {
            copy();
            return true;
        }
        if (code == KeyEvent.KEYCODE_MOVE_END && Core.status(tab.id) != Core.FOLLOWING) {
            Core.hold(tab.id, true);
            showStrip();
            return true;
        }
        int page = Math.max(1, list.getChildCount() - 2);
        switch (code) {
            case KeyEvent.KEYCODE_PAGE_UP:
                return move(-page);
            case KeyEvent.KEYCODE_PAGE_DOWN:
                return move(page);
            case KeyEvent.KEYCODE_MOVE_HOME:
                return move(-lines.count);
            case KeyEvent.KEYCODE_DPAD_UP:
                return list.hasFocus() && move(-1);
            case KeyEvent.KEYCODE_DPAD_DOWN:
                return list.hasFocus() && move(1);
            default:
                return false;
        }
    }

    void gone() {
        if (open != null)
            open.dismiss();
    }
}
