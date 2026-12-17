package com.quevu;

import android.graphics.Typeface;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.View;
import android.widget.Button;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import java.util.HashMap;

/** The page of a table of controls. All the tables share it. */
final class Table {
    final LinearLayout all;
    private final Screen screen;
    private final Buttons verbs;
    private final ScrollView page;
    private final LinearLayout list;
    private final HashMap<Integer, Row> rows = new HashMap<>();
    private final TextView note;
    private Core.Tab tab;

    private interface Press {
        void on(int verb);
    }

    Table(Screen s) {
        screen = s;
        all = new LinearLayout(s);
        all.setOrientation(LinearLayout.VERTICAL);
        verbs = new Buttons(new Press() {
            @Override
            public void on(int verb) {
                if (tab != null)
                    Core.tabVerb(tab.id, verb);
            }
        });
        verbs.setPadding(s.dp(16), 0, s.dp(8), 0);
        all.addView(verbs, new LinearLayout.LayoutParams(-1, -2));
        list = new LinearLayout(s);
        list.setOrientation(LinearLayout.VERTICAL);
        page = new ScrollView(s);
        page.addView(list);
        all.addView(page, new LinearLayout.LayoutParams(-1, 0, 1));
        note = new TextView(s);
        note.setMaxLines(3);
        note.setEllipsize(TextUtils.TruncateAt.END);
        note.setPadding(s.dp(16), s.dp(14), s.dp(16), s.dp(14));
        all.addView(note, new LinearLayout.LayoutParams(-1, -2));
    }

    /** The table of a tab, from now on; null for none. */
    void show(Core.Tab t) {
        boolean other = t != tab;
        tab = t;
        if (other) {
            list.removeAllViews();
            rows.clear();
            page.scrollTo(0, 0);
        }
        if (t == null)
            return;
        verbs.show(t.verbs);
        showNote();
        // The ones that went, and then the new ones: they come at the end.
        for (int i = list.getChildCount() - 1; i >= 0; i--) {
            Row r = (Row) list.getChildAt(i).getTag();
            if (!t.controls.contains(r.control)) {
                list.removeViewAt(i);
                rows.remove(r.control.id);
            }
        }
        for (Core.Control c : t.controls)
            if (!rows.containsKey(c.id)) {
                Row r = new Row(c);
                rows.put(c.id, r);
                list.addView(r.all, new LinearLayout.LayoutParams(-1, -2));
            }
    }

    void showNote() {
        if (tab == null)
            return;
        note.setText(tab.note);
        note.setVisibility(tab.note.isEmpty() ? View.GONE : View.VISIBLE);
    }

    void showControl(Core.Control c) {
        Row r = rows.get(c.id);
        if (r != null)
            r.show();
    }

    /**
     * A row of verbs. What changes of a button is changed on it: there may
     * be a finger there, and a button that is another by the time it goes up
     * was not pressed.
     */
    private final class Buttons extends HorizontalScrollView {
        private final LinearLayout in = new LinearLayout(screen);
        private final Press press;
        private Core.Verbs shown = Core.Verbs.NONE;

        Buttons(Press p) {
            super(screen);
            press = p;
            setHorizontalScrollBarEnabled(false);
            addView(in);
            setVisibility(GONE);
        }

        void show(Core.Verbs v) {
            if (v == shown)
                return;
            shown = v;
            setVisibility(v.labels.length == 0 ? GONE : VISIBLE);
            while (in.getChildCount() > v.labels.length)
                in.removeViewAt(in.getChildCount() - 1);
            for (int i = 0; i < v.labels.length; i++) {
                Button b = (Button) in.getChildAt(i);
                if (b == null)
                    in.addView(b = button(i), place());
                if (!v.labels[i].contentEquals(b.getText()))
                    b.setText(v.labels[i]); // the box of a checkable one comes in it
                boolean on = (v.marks[i * 2 + 1] & Core.VERB_DISABLED) == 0;
                // The keyboard on a button that goes off moves on to the next
                // one, as Tab would: Android would take it to the top.
                if (!on && b.isFocused()) {
                    View next = b.focusSearch(View.FOCUS_FORWARD);
                    if (next != null)
                        next.requestFocus();
                }
                b.setEnabled(on);
                b.setAlpha(on ? 1 : 0.6f); // not every theme dims it
            }
        }

        private LinearLayout.LayoutParams place() {
            LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-2, screen.dp(48));
            p.rightMargin = screen.dp(8);
            return p;
        }

        private Button button(final int i) {
            Button b = new Button(screen);
            b.setAllCaps(false);
            b.setOnClickListener(new View.OnClickListener() {
                @Override
                public void onClick(View w) {
                    press.on(shown.marks[i * 2]);
                }
            });
            return b;
        }
    }

    private final class Row {
        final LinearLayout all = new LinearLayout(screen);
        final Core.Control control;
        private final Light light = new Light(screen);
        private final TextView state;
        private final Buttons buttons;

        Row(Core.Control c) {
            control = c;
            all.setTag(this);
            all.setPadding(screen.dp(16), screen.dp(12), screen.dp(16), screen.dp(4));
            LinearLayout.LayoutParams l = new LinearLayout.LayoutParams(screen.dp(14), screen.dp(14));
            l.topMargin = screen.dp(5);
            l.rightMargin = screen.dp(14);
            all.addView(light, l);
            LinearLayout column = new LinearLayout(screen);
            column.setOrientation(LinearLayout.VERTICAL);
            TextView name = new TextView(screen);
            name.setText(c.name);
            name.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
            name.setTypeface(null, Typeface.NORMAL);
            name.setTextColor(screen.themed(android.R.attr.textColorPrimary));
            column.addView(name);
            state = new State();
            column.addView(state, new LinearLayout.LayoutParams(-1, -2));
            buttons = new Buttons(new Press() {
                @Override
                public void on(int verb) {
                    Core.controlVerb(control.id, verb);
                }
            });
            column.addView(buttons);
            all.addView(column, new LinearLayout.LayoutParams(0, -2, 1));
            show();
        }

        void show() {
            light.set(control.rgb, control.light);
            if (!control.state.contentEquals(state.getText()))
                state.setText(control.state);
            if (!control.state.isEmpty())
                state.setVisibility(View.VISIBLE);
            buttons.show(control.verbs);
        }
    }

    /**
     * The text of a control. It may change twice a second and be now one
     * line and now two: it keeps the room it has had, so that the buttons
     * under it stay where they are.
     */
    private final class State extends TextView {
        private int room;

        State() {
            super(screen);
            setVisibility(GONE);
        }

        @Override
        protected void onMeasure(int w, int h) {
            super.onMeasure(w, h);
            // The parents measure more than once, with other widths: only
            // the one it has counts.
            if (MeasureSpec.getMode(w) != MeasureSpec.EXACTLY || MeasureSpec.getSize(w) != getWidth())
                return;
            room = Math.max(room, getMeasuredHeight());
            setMeasuredDimension(getMeasuredWidth(), room);
        }

        @Override
        protected void onSizeChanged(int w, int h, int oldW, int oldH) {
            super.onSizeChanged(w, h, oldW, oldH);
            // In a phone that is turned the lines are others.
            if (w != oldW)
                room = h;
        }
    }
}
