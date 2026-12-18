package com.quevu;

import android.graphics.Canvas;
import android.graphics.ColorFilter;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.PixelFormat;
import android.graphics.Rect;
import android.graphics.drawable.Drawable;

/** The drawings on the buttons of a console: no two phones have the same signs in their fonts. */
final class Glyph extends Drawable {
    static final int HOLD = 0, PLAY = 1, FIND = 2, OLDER = 3, NEWER = 4, CLOCK = 5, CLOSE = 6;

    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final int what;
    private final int size;

    Glyph(int what, int size, int color) {
        this.what = what;
        this.size = size;
        paint.setColor(color);
        paint.setStrokeCap(Paint.Cap.ROUND);
        paint.setStrokeJoin(Paint.Join.ROUND);
    }

    @Override
    public int getIntrinsicWidth() {
        return size;
    }

    @Override
    public int getIntrinsicHeight() {
        return size;
    }

    /** On a square of 24 by 24. */
    @Override
    public void draw(Canvas c) {
        Rect b = getBounds();
        c.save();
        c.translate(b.left, b.top);
        c.scale(b.width() / 24f, b.height() / 24f);
        boolean full = what == HOLD || what == PLAY;
        paint.setStyle(full ? Paint.Style.FILL : Paint.Style.STROKE);
        paint.setStrokeWidth(2);
        Path p = new Path();
        switch (what) {
            case HOLD:
                p.addRect(7, 5, 10.5f, 19, Path.Direction.CW);
                p.addRect(13.5f, 5, 17, 19, Path.Direction.CW);
                break;
            case PLAY:
                p.moveTo(8, 5);
                p.lineTo(19, 12);
                p.lineTo(8, 19);
                p.close();
                break;
            case FIND:
                p.addCircle(10.5f, 10.5f, 5.5f, Path.Direction.CW);
                p.moveTo(14.8f, 14.8f);
                p.lineTo(19.5f, 19.5f);
                break;
            case OLDER:
                p.moveTo(6, 15);
                p.lineTo(12, 9);
                p.lineTo(18, 15);
                break;
            case NEWER:
                p.moveTo(6, 9);
                p.lineTo(12, 15);
                p.lineTo(18, 9);
                break;
            case CLOCK:
                p.addCircle(12, 12, 8, Path.Direction.CW);
                p.moveTo(12, 7.5f);
                p.lineTo(12, 12);
                p.lineTo(15, 14);
                break;
            default:
                p.moveTo(7, 7);
                p.lineTo(17, 17);
                p.moveTo(17, 7);
                p.lineTo(7, 17);
                break;
        }
        c.drawPath(p, paint);
        c.restore();
    }

    @Override
    public void setAlpha(int alpha) {
        paint.setAlpha(alpha);
    }

    @Override
    public void setColorFilter(ColorFilter f) {
        paint.setColorFilter(f);
    }

    @Override
    @SuppressWarnings("deprecation")
    public int getOpacity() {
        return PixelFormat.TRANSLUCENT;
    }
}
