package com.quevu;

import android.annotation.TargetApi;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.os.Build;
import android.os.Bundle;
import android.text.TextUtils;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.inputmethod.InputMethodManager;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.window.OnBackInvokedCallback;
import android.window.OnBackInvokedDispatcher;

/** The screen: it shows what Core holds, and may be made again at any time. */
public final class Screen extends Activity {
    private TextView title;
    private Button menu;
    private LinearLayout row;
    private HorizontalScrollView bar;
    // What is under the tabs: one of these three.
    private Console console;
    private Table table;
    private FrameLayout guests;
    private int shownFront;
    boolean inSight;
    private int keyTaken;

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
        if (Build.VERSION.SDK_INT >= 33)
            watchBack();
        Core.screenHere(this, arguments());
    }

    /** What quevu-apk was told to give to main. */
    private String arguments() {
        try {
            Bundle b = getPackageManager().getApplicationInfo(getPackageName(), PackageManager.GET_META_DATA).metaData;
            return b == null ? "" : b.getString("quevu.args", "");
        } catch (PackageManager.NameNotFoundException e) {
            return "";
        }
    }

    @Override
    protected void onStart() {
        super.onStart();
        inSight = true;
    }

    @Override
    protected void onStop() {
        inSight = false;
        super.onStop();
    }

    /** A window with the keyboard is in sight, whatever was asked before. */
    @Override
    public void onWindowFocusChanged(boolean has) {
        super.onWindowFocusChanged(has);
        if (has)
            inSight = true;
    }

    /**
     * Sends the program to the back. It is out of sight from then on, not
     * once the system has finished moving it: what it asks for afterwards
     * would open behind.
     */
    void away() {
        if (moveTaskToBack(true))
            inSight = false;
    }

    @Override
    protected void onDestroy() {
        console.gone();
        guests.removeAllViews();
        Core.screenGone(this);
        super.onDestroy();
        if (Core.ended)
            System.exit(0);
    }

    @Override
    public void onRequestPermissionsResult(int request, String[] names, int[] results) {
        Background.permission(this, request, results);
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        Core.answer(request, result, data);
    }

    /**
     * Back takes away what the console in front has open, or is for the guest
     * in front, if it has a use for it. Then it goes to the first tab; and
     * from there it is the user who wants to leave, as with the button that
     * closes a window. What that means is for the program to say.
     */
    private void goBack() {
        if (console.back() || Core.key(Core.KEY_BACK, 0))
            return;
        if (!Core.tabs.isEmpty() && Core.front != Core.tabs.get(0).id)
            Core.tabSelect(Core.tabs.get(0).id);
        else if (!Core.back())
            away();
    }

    @Override
    @SuppressWarnings("deprecation") // Up to Android 12; what came later is in watchBack.
    public void onBackPressed() {
        goBack();
    }

    @TargetApi(33)
    private void watchBack() {
        getOnBackInvokedDispatcher().registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT,
                new OnBackInvokedCallback() {
                    @Override
                    public void onBackInvoked() {
                        goBack();
                    }
                });
    }

    /** A keyboard with keys: some are for the guest in front, if it wants them, and some for a console. */
    @Override
    public boolean dispatchKeyEvent(KeyEvent e) {
        int code = e.getKeyCode();
        if (e.getAction() == KeyEvent.ACTION_DOWN) {
            keyTaken = console.key(code, e) || guests.hasFocus() && offer(code, e) ? code : 0;
            if (keyTaken != 0)
                return true;
        } else if (code == keyTaken) {
            return true;
        }
        return super.dispatchKeyEvent(e);
    }

    private static boolean offer(int code, KeyEvent e) {
        int key;
        switch (code) {
            case KeyEvent.KEYCODE_ENTER:
            case KeyEvent.KEYCODE_NUMPAD_ENTER:
                key = Core.KEY_ENTER;
                break;
            case KeyEvent.KEYCODE_ESCAPE:
                key = Core.KEY_ESCAPE;
                break;
            case KeyEvent.KEYCODE_TAB:
                key = Core.KEY_TAB;
                break;
            case KeyEvent.KEYCODE_F3:
                key = Core.KEY_F3;
                break;
            case KeyEvent.KEYCODE_F:
                if (!e.isCtrlPressed())
                    return false;
                key = Core.KEY_FIND;
                break;
            default:
                return false;
        }
        return Core.key(key, (e.isShiftPressed() ? Core.MOD_SHIFT : 0) | (e.isCtrlPressed() ? Core.MOD_CTRL : 0)
                | (e.isAltPressed() ? Core.MOD_ALT : 0));
    }

    void showKeyboard(final View v) {
        v.requestFocus();
        v.post(new Runnable() {
            @Override
            public void run() {
                getSystemService(InputMethodManager.class).showSoftInput(v, 0);
            }
        });
    }

    void hideKeyboard() {
        InputMethodManager m = getSystemService(InputMethodManager.class);
        m.hideSoftInputFromWindow(getWindow().getDecorView().getWindowToken(), 0);
    }

    /** A guest has no use for the keyboard any more: the row of tabs has it. */
    void leave() {
        if (guests.hasFocus() && !row.requestFocus())
            guests.clearFocus();
    }

    /** Under a light screen the icons of the system have to be dark. */
    @SuppressWarnings("deprecation")
    private void lightBars() {
        getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR
                | View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR);
    }

    int dp(int n) {
        return Math.round(n * getResources().getDisplayMetrics().density);
    }

    int themed(int attr) {
        TypedValue v = new TypedValue();
        getTheme().resolveAttribute(attr, v, true);
        return v.resourceId != 0 ? getColor(v.resourceId) : v.data;
    }

    Button flat(String words) {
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
                Menus.open(Screen.this, v, Core.find(Core.front));
            }
        });
        head.addView(menu, new LinearLayout.LayoutParams(dp(48), dp(48)));
        all.addView(head, new LinearLayout.LayoutParams(-1, dp(48)));

        row = new LinearLayout(this);
        bar = new HorizontalScrollView(this);
        bar.setHorizontalScrollBarEnabled(false);
        bar.addView(row);
        all.addView(bar, new LinearLayout.LayoutParams(-1, -2));

        FrameLayout body = new FrameLayout(this);
        console = new Console(this);
        table = new Table(this);
        guests = new FrameLayout(this);
        body.addView(table.all, new FrameLayout.LayoutParams(-1, -1));
        body.addView(console.all, new FrameLayout.LayoutParams(-1, -1));
        body.addView(guests, new FrameLayout.LayoutParams(-1, -1));
        all.addView(body, new LinearLayout.LayoutParams(-1, 0, 1));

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

    /** Shows everything again, as it is in Core. */
    void rebuild() {
        setTitle(Core.title);
        title.setText(Core.title);
        showMenuButton();
        showTabs();
        showGuests();
        Core.Tab t = Core.find(Core.front);
        boolean lines = t != null && t.isConsole(), controls = t != null && t.controls != null;
        console.all.setVisibility(lines ? View.VISIBLE : View.INVISIBLE);
        table.all.setVisibility(controls ? View.VISIBLE : View.INVISIBLE);
        console.show(lines ? t : null);
        table.show(controls ? t : null);
    }

    /**
     * Guests are all here, with the place they have when they are in front:
     * none of them is measured again because another tab was chosen.
     */
    private void showGuests() {
        for (Core.Tab t : Core.tabs) {
            if (t.place == null)
                continue;
            Core.take(t.place, guests);
            t.place.setVisibility(t.id == Core.front ? View.VISIBLE : View.INVISIBLE);
        }
    }

    void showMenuButton() {
        menu.setVisibility(Menus.any(Core.find(Core.front)) ? View.VISIBLE : View.INVISIBLE);
    }

    /**
     * The row of tabs. The buttons are used again, as they come: one may have
     * a finger on it. One tab alone needs no row, unless it carries a mark
     * to ask for it to be closed. The mark is a button of its own after the
     * name of the tab: pressing it does not choose the tab.
     */
    void showTabs() {
        int accent = themed(android.R.attr.colorAccent);
        int plain = themed(android.R.attr.textColorSecondary);
        boolean marks = false;
        for (Core.Tab t : Core.tabs)
            marks |= t.closable;
        bar.setVisibility(Core.tabs.size() > 1 || marks ? View.VISIBLE : View.GONE);
        while (row.getChildCount() > Core.tabs.size())
            row.removeViewAt(row.getChildCount() - 1);
        for (int i = 0; i < Core.tabs.size(); i++) {
            Core.Tab t = Core.tabs.get(i);
            LinearLayout cell = (LinearLayout) row.getChildAt(i);
            if (cell == null)
                row.addView(cell = tabCell(), new LinearLayout.LayoutParams(-2, dp(44)));
            Button b = (Button) cell.getChildAt(0);
            Button x = (Button) cell.getChildAt(1);
            x.setVisibility(t.closable ? View.VISIBLE : View.GONE);
            x.setTextColor(plain);
            x.setTag(t.id);
            boolean front = t.id == Core.front;
            String words = t.unseen ? t.title + " •" : t.title;
            if (!words.contentEquals(b.getText()))
                b.setText(words);
            b.setTextColor(front ? accent : plain);
            b.setTypeface(null, front ? Typeface.BOLD : Typeface.NORMAL);
            b.setSelected(front);
            boolean came = front && (b.getTag() == null || shownFront != t.id);
            b.setTag(t.id);
            if (came)
                bringInSight(cell);
        }
        shownFront = Core.front;
    }

    /** What the row holds for a tab: its name, and its closing mark. */
    private LinearLayout tabCell() {
        LinearLayout cell = new LinearLayout(this);
        cell.addView(tabButton(), new LinearLayout.LayoutParams(-2, -1));
        Button x = flat("\u00d7");
        x.setPadding(0, 0, 0, 0);
        x.setMinWidth(0);
        x.setMinimumWidth(0);
        x.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Core.tabClose((int) v.getTag());
            }
        });
        cell.addView(x, new LinearLayout.LayoutParams(dp(40), -1));
        return cell;
    }

    private Button tabButton() {
        Button b = flat("");
        b.setPadding(dp(16), 0, dp(16), 0);
        b.setOnClickListener(new View.OnClickListener() {
            @Override
            public void onClick(View v) {
                Core.tabSelect((int) v.getTag());
            }
        });
        return b;
    }

    private void bringInSight(final View b) {
        bar.post(new Runnable() {
            @Override
            public void run() {
                if (b.getLeft() < bar.getScrollX() || b.getRight() > bar.getScrollX() + bar.getWidth())
                    bar.smoothScrollTo(Math.max(0, b.getLeft() - dp(16)), 0);
            }
        });
    }

    // ---- what changes in the page in front ----

    void showLines() {
        console.showLines();
    }

    void showControl(Core.Control c) {
        table.showControl(c);
    }

    void showNote() {
        console.showStrip();
        table.showNote();
    }

    void showTexts() {
        console.showTexts();
    }

    void openSearch() {
        console.openSearch();
    }
}
