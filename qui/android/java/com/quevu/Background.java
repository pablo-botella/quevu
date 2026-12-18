package com.quevu;

import android.Manifest;
import android.app.AlertDialog;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.ComponentName;
import android.content.Context;
import android.content.DialogInterface;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ServiceInfo;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.drawable.Icon;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.util.Log;

/**
 * What keeps a program running without a screen, for the Go package
 * qandroid. It does nothing unless the program asks and the user agrees,
 * and is in a package only if it was built with -background. Everything
 * but request and release is on the main thread.
 */
public final class Background extends Service {
    // In the order of qandroid.
    private static final int STARTED = 0, REFUSED = 1, NO_SCREEN = 2, NOT_BUILT = 3, FAILED = 4;
    private static final int PERMISSION = 7001, NOTICE = 1;
    private static final String CHANNEL = "quevu.background", STOP = "com.quevu.STOP";
    private static final int TITLE = 0, TEXT = 1, STOP_WORD = 2, ASK = 3, YES = 4, NO = 5;

    private static final Handler main = new Handler(Looper.getMainLooper());
    private static Background running;
    private static String[] words;
    private static boolean awake;
    // What is waiting for the user: nothing, our question, or Android's.
    private static final int IDLE = 0, ASKING = 1, PERMITTING = 2;
    private static int stage;
    private static String[] wanted;
    private static boolean wantedAwake;
    private static AlertDialog question;

    private PowerManager.WakeLock lock;

    // In qandroid; a program without that package does not have them.
    private static native void attach();
    private static native void answer(int code);
    private static native void stopped();

    static void load() {
        try {
            attach();
        } catch (UnsatisfiedLinkError e) {
            // This program has no use for it.
        }
    }

    /** From any thread. The answer comes by answer. */
    static void request(final String[] w, final boolean keepAwake) {
        main.post(new Runnable() {
            @Override
            public void run() {
                wanted = w;
                wantedAwake = keepAwake;
                if (running != null) {
                    words = wanted;
                    awake = wantedAwake;
                    running.show();
                    answer(STARTED);
                    return;
                }
                Screen s = Core.screen;
                if (s == null) {
                    answer(NO_SCREEN);
                    return;
                }
                try {
                    s.getPackageManager().getServiceInfo(new ComponentName(s, Background.class), 0);
                } catch (PackageManager.NameNotFoundException e) {
                    answer(NOT_BUILT);
                    return;
                }
                if (wanted[ASK].isEmpty())
                    permit(s);
                else
                    ask(s);
            }
        });
    }

    /** From any thread. */
    static void release() {
        main.post(new Runnable() {
            @Override
            public void run() {
                end();
            }
        });
    }

    static void end() {
        if (running != null)
            running.finish();
    }

    private static void settle(int code) {
        stage = IDLE;
        answer(code);
    }

    private static void ask(final Screen s) {
        stage = ASKING;
        question = new AlertDialog.Builder(s).setTitle(wanted[TITLE]).setMessage(wanted[ASK])
                .setPositiveButton(wanted[YES], new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface d, int which) {
                        permit(s);
                    }
                }).setNegativeButton(wanted[NO], new DialogInterface.OnClickListener() {
                    @Override
                    public void onClick(DialogInterface d, int which) {
                        settle(REFUSED);
                    }
                }).setOnCancelListener(new DialogInterface.OnCancelListener() {
                    @Override
                    public void onCancel(DialogInterface d) {
                        settle(REFUSED);
                    }
                }).show();
    }

    /** A new screen: a question that was open goes on in it. */
    static void screenHere(Screen s) {
        if (stage == ASKING)
            ask(s);
    }

    static void screenGone() {
        if (question != null)
            question.dismiss();
        question = null;
    }

    /** The notice cannot be hidden from the user, so it needs their leave. */
    private static void permit(Screen s) {
        if (Build.VERSION.SDK_INT >= 33
                && s.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            stage = PERMITTING;
            s.requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, PERMISSION);
            return;
        }
        begin(s);
    }

    static void permission(Screen s, int request, int[] results) {
        if (request != PERMISSION || stage != PERMITTING)
            return;
        if (results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED)
            begin(s);
        else
            settle(REFUSED);
    }

    private static void begin(Screen s) {
        words = wanted;
        awake = wantedAwake;
        try {
            s.getApplicationContext().startForegroundService(new Intent(s, Background.class));
        } catch (RuntimeException e) {
            Log.e("quevu", "to run without a screen", e);
            settle(FAILED);
        }
    }

    // ---- the service ----

    @Override
    public IBinder onBind(Intent i) {
        return null;
    }

    @Override
    public int onStartCommand(Intent i, int flags, int id) {
        if (i != null && STOP.equals(i.getAction())) {
            if (running != null) {
                finish();
                stopped();
            }
            stopSelf();
            return START_NOT_STICKY;
        }
        if (words == null) {
            // Another process than the one that asked.
            stopSelf();
            return START_NOT_STICKY;
        }
        try {
            NotificationChannel c = new NotificationChannel(CHANNEL, words[TITLE], NotificationManager.IMPORTANCE_LOW);
            getSystemService(NotificationManager.class).createNotificationChannel(c);
            if (Build.VERSION.SDK_INT >= 34)
                startForeground(NOTICE, notice(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
            else
                startForeground(NOTICE, notice());
        } catch (RuntimeException e) {
            Log.e("quevu", "to run without a screen", e);
            stopSelf();
            settle(FAILED);
            return START_NOT_STICKY;
        }
        running = this;
        hold();
        settle(STARTED);
        // Never again by itself.
        return START_NOT_STICKY;
    }

    @Override
    public void onTaskRemoved(Intent root) {
        Core.taskGone();
    }

    @Override
    public void onDestroy() {
        if (running == this)
            running = null;
        letGo();
        super.onDestroy();
    }

    private void finish() {
        running = null;
        letGo();
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }

    private void show() {
        hold();
        getSystemService(NotificationManager.class).notify(NOTICE, notice());
    }

    private void hold() {
        if (!awake) {
            letGo();
        } else if (lock == null) {
            lock = getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "quevu:background");
            lock.acquire();
        }
    }

    private void letGo() {
        if (lock != null)
            lock.release();
        lock = null;
    }

    private Notification notice() {
        Intent open = new Intent(this, Screen.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        Intent stop = new Intent(this, Background.class).setAction(STOP);
        int fixed = PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT;
        Icon icon = Icon.createWithBitmap(drawing());
        Notification.Builder b = new Notification.Builder(this, CHANNEL).setSmallIcon(icon)
                .setContentTitle(words[TITLE]).setContentText(words[TEXT]).setOngoing(true).setOnlyAlertOnce(true)
                .setContentIntent(PendingIntent.getActivity(this, 0, open, fixed))
                .addAction(new Notification.Action.Builder(icon, words[STOP_WORD],
                        PendingIntent.getService(this, 0, stop, fixed)).build());
        if (Build.VERSION.SDK_INT >= 31)
            b.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
        return b.build();
    }

    /** Three lines, one after another: a queue. */
    private static Bitmap drawing() {
        Bitmap b = Bitmap.createBitmap(48, 48, Bitmap.Config.ARGB_8888);
        Canvas c = new Canvas(b);
        Paint p = new Paint(Paint.ANTI_ALIAS_FLAG);
        p.setColor(0xffffffff);
        p.setStrokeWidth(6);
        p.setStrokeCap(Paint.Cap.ROUND);
        for (int y = 12; y <= 36; y += 12) {
            c.drawPoint(9, y, p);
            c.drawLine(19, y, 40, y, p);
        }
        return b;
    }
}
