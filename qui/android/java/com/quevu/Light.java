package com.quevu;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.view.View;

/** The light of a control: full, or a ring, steady or blinking. */
final class Light extends View {
    private static final int HALF = 500;
    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private int rgb;
    private int attrs;
    private boolean dark;

    private final Runnable turn = new Runnable() {
        @Override
        public void run() {
            dark = !dark;
            invalidate();
            postDelayed(this, HALF);
        }
    };

    Light(Context c) {
        super(c);
    }

    void set(int color, int how) {
        if (color == rgb && how == attrs)
            return;
        rgb = color;
        attrs = how;
        blink();
        invalidate();
    }

    private void blink() {
        removeCallbacks(turn);
        dark = false;
        if ((attrs & Core.BLINK) != 0 && isAttachedToWindow())
            postDelayed(turn, HALF);
    }

    @Override
    protected void onAttachedToWindow() {
        super.onAttachedToWindow();
        blink();
    }

    @Override
    protected void onDetachedFromWindow() {
        super.onDetachedFromWindow();
        removeCallbacks(turn);
    }

    @Override
    protected void onDraw(Canvas c) {
        float line = getWidth() / 7f, r = Math.min(getWidth(), getHeight()) / 2f - line;
        boolean ring = dark || (attrs & Core.HOLLOW) != 0;
        paint.setColor(0xff000000 | rgb);
        paint.setStrokeWidth(line);
        paint.setStyle(ring ? Paint.Style.STROKE : Paint.Style.FILL_AND_STROKE);
        c.drawCircle(getWidth() / 2f, getHeight() / 2f, r, paint);
    }
}
