package com.dsh.gw7;

import android.app.AlarmManager;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.graphics.PixelFormat;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.View;
import android.view.WindowManager;

import java.io.File;
import java.io.FileOutputStream;
import java.io.OutputStreamWriter;
import java.io.Writer;
import java.util.ArrayList;
import java.util.List;

/**
 * 前台服务：启动并守护单个 libhub.so（Go 网关，17864）。
 *
 * 前台服务类型 specialUse（Android 14+ 必需，否则 startForeground 抛异常闪退）。
 *
 * 保活照 WorkBuddy 那套（wb2api 壳，用户实测可用）——**不是只有 wakelock**：
 *   1) CPU：PARTIAL_WAKE_LOCK，屏灭时 CPU 不睡、看门狗线程与 Go 定时器continue跑;
 *   2) Wi-Fi：WIFI_MODE_FULL_HIGH_PERF 锁（局域网访问场景，屏灭 Wi-Fi 不休眠）;
 *   3) 常驻图层：1x1 全透明悬浮窗 → 系统认为本进程有可见窗口 → 不进 app-freezer;
 *      本条是「退后台被冻住」的正解（实测 wakelock 被 Force Released 后仍被冻）;
 *   4) 进程看门狗：5s tick，子进程不在/僵死就拉起（退避 2s→60s）;
 *   5) 系统级兜底：AlarmManager 5 分钟一次性 alarm（每轮重臂）+ JobScheduler 15 分钟
 *      周期任务（setPersisted 跨重启仍在）+ BootReceiver 开机/升级自启。
 *
 * 为什么必须多层：本机实测 dumpsys power 里有
 *   Force Released WakeLocks: PARTIAL_WAKE_LOCK 'gw7:gateway'（uid=10422 pid=14578）
 * 且 `dumpsys deviceidle whitelist | grep gw7` 为空 → 单靠 wakelock 挡不住冻结。
 * wb2api 之所以没被冻，是因为它在白名单里（user,com.dsh.wb2api,10309）+ 有常驻图层。
 */
public class GatewayService extends Service {
    public static final String ACTION_STOP = "com.dsh.gw7.action.STOP";
    public static final String ACTION_WATCH = "com.dsh.gw7.action.WATCH";
    public static final String EXTRA_RESTART = "restart";

    static final String TAG = "GW7.Gateway";
    static final String CHANNEL = "gw7-gw";
    static final String PREF = "gw7";
    static final int NOTIF_ID = 1001;

    // 看门狗参数（与 wb2api 同款）
    static final long TICK_MS = 5_000L;
    static final long GRACE_MS = 45_000L;
    static final long STABLE_MS = 120_000L;
    static final long ALARM_MS = 5 * 60_000L;
    static final int ALARM_REQ = 7;

    static volatile Process child;
    static volatile boolean watching = false;
    static volatile boolean userStop = false;
    static volatile int restarts = 0;
    static volatile int freezes = 0;
    static volatile String freezeText = "";
    static volatile long lastTickAt = 0;
    static volatile long startedAt = 0;
    static volatile PowerManager.WakeLock wake;
    static volatile android.net.wifi.WifiManager.WifiLock wifiLock;
    static volatile View overlay;
    static volatile String overlayErr = "";
    // 状态：0 停 / 1 启动中 / 2 运行中
    static volatile int status = 0;
    static volatile String stateText = "未启动";
    static volatile String reasonText = "服务尚未启动";

    private final Handler watchdog = new Handler(Looper.getMainLooper());
    private Thread watchThread;

    public static int statusOf() { return status; }
    public static String stateText() { return stateText; }
    public static String reasonText() { return reasonText; }
    public static int freezeCount() { return freezes; }
    public static String freezeText() { return freezeText; }
    public static String overlayError() { return overlayErr; }
    public static boolean wakeHeld() {
        try { return wake != null && wake.isHeld(); } catch (Throwable t) { return false; }
    }

    // ---- 对外状态（机器可读，界面读这个，不解析中文） ----
    static void setState(int st, String text, String why) {
        status = st;
        stateText = text;
        if (why != null) reasonText = why;
    }

    // ---- 启动/停止入口 ----
    public static void start(Context c) {
        Intent i = new Intent(c, GatewayService.class);
        try {
            if (Build.VERSION.SDK_INT >= 26) c.startForegroundService(i);
            else c.startService(i);
        } catch (Throwable t) {
            reasonText = "服务启动被系统拒：" + t.getClass().getSimpleName();
        }
    }

    public static void stop(Context c) {
        userStop = true;
        try {
            c.getSharedPreferences(PREF, MODE_PRIVATE).edit()
                    .putBoolean("user_stop", true).apply();
        } catch (Throwable ignored) {}
        cancelAlarm(c);
        ReviveJobService.cancel(c);
        setState(0, "已停止", "用户点了停止，不再自愈");
        try { c.stopService(new Intent(c, GatewayService.class)); } catch (Throwable ignored) {}
    }

    // ================= Service 生命周期 =================

    @Override
    public void onCreate() {
        super.onCreate();
        createChannel();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent != null && ACTION_STOP.equals(intent.getAction())) {
            stop(this);
            return START_NOT_STICKY;
        }
        try {
            userStop = getSharedPreferences(PREF, MODE_PRIVATE).getBoolean("user_stop", false);
        } catch (Throwable ignored) {
        }
        if (userStop) {
            setState(0, "已停止", "用户在 App 里点了停止，不再自愈");
            stopSelf();
            return START_NOT_STICKY;
        }
        String fgsErr = startForegroundCompat();
        if (fgsErr != null) {
            setState(0, "前台服务起不来", fgsErr);
            appLog("前台服务起不来：" + fgsErr);
            stopSelf();
            return START_NOT_STICKY;
        }
        holdWake();
        armAlarm(this);
        ReviveJobService.schedule(this);
        startWatchdog();

        boolean restarting = intent != null && intent.getBooleanExtra(EXTRA_RESTART, false);
        if (restarting) {
            restartGateway();
        } else if (!alive()) {
            if (portUp()) {
                setState(2, "端口已被占用（复用现有实例）", "17864 上已有实例在服务，不抢端口");
            } else {
                startedAt = SystemClock.elapsedRealtime();
                startGateway();
            }
        }
        lastTickAt = SystemClock.elapsedRealtime();
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        watching = false;
        killProc();
        releaseWake();
        setState(0, "已停止", userStop ? "用户点了停止，不再自愈" : "服务被系统销毁，等待 alarm/Job 拉起");
        if (!userStop) {
            appLog("服务被销毁（非用户操作）→ 重挂 alarm + JobScheduler 兜底");
            armAlarm(this);
            ReviveJobService.schedule(this);
        }
        super.onDestroy();
    }

    /** 任务列表被划掉：stopWithTask=false 时服务还活着，兜底重挂一遍 */
    @Override
    public void onTaskRemoved(Intent root) {
        appLog("任务列表被划掉：服务继续跑（stopWithTask=false），已重挂兜底");
        armAlarm(this);
        ReviveJobService.schedule(this);
        super.onTaskRemoved(root);
    }

    @Override
    public IBinder onBind(Intent intent) { return null; }

    // ================= 保活：wakelock + wifi + 常驻图层 =================

    /**
     * 三件套：CPU 锁（屏灭不睡）+ Wi-Fi 锁（局域网）+ 常驻图层（不被判缓存态）。
     * 照 wb2api GatewayService.holdWake()。
     */
    void holdWake() {
        try {
            if (wake == null) {
                PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
                if (pm != null) {
                    wake = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "gw7:gateway");
                    wake.setReferenceCounted(false);
                }
            }
            if (wake != null && !wake.isHeld()) wake.acquire();
        } catch (Throwable ignored) {}
        try {
            if (wifiLock == null) {
                android.net.wifi.WifiManager wm =
                        (android.net.wifi.WifiManager) getApplicationContext()
                                .getSystemService(Context.WIFI_SERVICE);
                if (wm != null) {
                    try {
                        wifiLock = wm.createWifiLock(
                                android.net.wifi.WifiManager.WIFI_MODE_FULL_HIGH_PERF, "gw7:wifi");
                    } catch (Throwable t) {
                        wifiLock = wm.createWifiLock(
                                android.net.wifi.WifiManager.WIFI_MODE_FULL, "gw7:wifi");
                    }
                    wifiLock.setReferenceCounted(false);
                }
            }
            if (wifiLock != null && !wifiLock.isHeld()) wifiLock.acquire();
        } catch (Throwable ignored) {}
        installOverlay();
    }

    static final Object OVERLAY_LOCK = new Object();

    /**
     * 1x1 全透明、不接收触摸的常驻悬浮窗。
     * 系统的调度按进程「可见性」分级：有可见窗口的进程不会被判为缓存态，
     * 也就不进 app-freezer。本机实测 wakelock 会被 Force Released，
     * 这条是防冻结的关键（需要「显示在其他应用上层」权限，没给就静默跳过）。
     */
    void installOverlay() {
        synchronized (OVERLAY_LOCK) {
            if (overlay != null) return;
            try {
                if (Build.VERSION.SDK_INT < 23 || !Settings.canDrawOverlays(this)) return;
                int type = Build.VERSION.SDK_INT >= 26
                        ? WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY
                        : WindowManager.LayoutParams.TYPE_PHONE;
                WindowManager.LayoutParams lp = new WindowManager.LayoutParams(
                        1, 1, type,
                        WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE
                                | WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE
                                | WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL,
                        PixelFormat.TRANSLUCENT);
                View v = new View(this);
                v.setAlpha(0f);
                WindowManager wm = (WindowManager) getSystemService(Context.WINDOW_SERVICE);
                if (wm == null) return;
                wm.addView(v, lp);
                overlay = v;
                overlayErr = "";
            } catch (Throwable t) {
                overlayErr = "常驻图层没加上（" + t.getClass().getSimpleName() + "）";
                appLog("常驻图层失败：" + t + "（系统可能仍会冻结本进程）");
            }
        }
    }

    static void removeOverlay() {
        synchronized (OVERLAY_LOCK) {
            View v = overlay;
            overlay = null;
            if (v == null) return;
            try {
                WindowManager wm = (WindowManager) v.getContext()
                        .getSystemService(Context.WINDOW_SERVICE);
                if (wm != null) wm.removeView(v);
            } catch (Throwable ignored) {}
        }
    }

    static void releaseWake() {
        try { if (wake != null && wake.isHeld()) wake.release(); } catch (Throwable ignored) {}
        try { if (wifiLock != null && wifiLock.isHeld()) wifiLock.release(); } catch (Throwable ignored) {}
        removeOverlay();
    }

    // ================= 系统级兜底：alarm + JobScheduler =================

    static boolean exactAlarmOk(Context c) {
        try {
            if (Build.VERSION.SDK_INT < 31) return true;
            AlarmManager am = (AlarmManager) c.getSystemService(Context.ALARM_SERVICE);
            return am == null || am.canScheduleExactAlarms();
        } catch (Throwable t) { return false; }
    }

    static void armAlarm(Context c) {
        try {
            AlarmManager am = (AlarmManager) c.getSystemService(Context.ALARM_SERVICE);
            if (am == null) return;
            Intent i = new Intent(c, GatewayService.class).setAction(ACTION_WATCH);
            int fl = PendingIntent.FLAG_UPDATE_CURRENT;
            if (Build.VERSION.SDK_INT >= 23) fl |= PendingIntent.FLAG_IMMUTABLE;
            PendingIntent pi = PendingIntent.getService(c, ALARM_REQ, i, fl);
            long due = SystemClock.elapsedRealtime() + ALARM_MS;
            boolean exact = exactAlarmOk(c);
            if (exact) am.setExactAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, due, pi);
            else am.setAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, due, pi);
        } catch (Throwable ignored) {}
    }

    static void cancelAlarm(Context c) {
        try {
            AlarmManager am = (AlarmManager) c.getSystemService(Context.ALARM_SERVICE);
            if (am == null) return;
            Intent i = new Intent(c, GatewayService.class).setAction(ACTION_WATCH);
            int fl = PendingIntent.FLAG_UPDATE_CURRENT;
            if (Build.VERSION.SDK_INT >= 23) fl |= PendingIntent.FLAG_IMMUTABLE;
            am.cancel(PendingIntent.getService(c, ALARM_REQ, i, fl));
        } catch (Throwable ignored) {}
    }

    // ================= 看门狗 =================

    void startWatchdog() {
        if (watching) return;
        watching = true;
        watchThread = new Thread(this::watchLoop, "gw7-watchdog");
        watchThread.setDaemon(true);
        watchThread.start();
    }

    void watchLoop() {
        while (watching) {
            sleep(TICK_MS);
            if (!watching) return;
            try {
                long now = SystemClock.elapsedRealtime();
                // 心跳断了 > 3 个 tick = 这段时间整个进程（连看门狗一起）被系统冻住了
                if (lastTickAt > 0 && now - lastTickAt > 3 * TICK_MS) {
                    freezes++;
                    long gap = (now - lastTickAt) / 1000;
                    freezeText = "系统冻了我 " + gap + " 秒";
                    appLog(freezeText);
                    setState(status, freezeText + "（已恢复）", freezeText);
                }
                lastTickAt = now;
                // 每轮重臂：armAlarm 是一次性的，不重臂 5 分钟后就没有第 3 层了
                armAlarm(this);
                if (!alive()) {
                    if (!portUp()) {
                        selfHeal("网关进程已退出");
                        lastTickAt = SystemClock.elapsedRealtime();
                        continue;
                    }
                } else if (!httpUp() && now - startedAt > GRACE_MS) {
                    selfHeal("健康检查 45s 无响应（僵死）");
                    lastTickAt = SystemClock.elapsedRealtime();
                    continue;
                }
                // 稳定一段时间就把自愈计数清零
                if (restarts > 0 && alive() && now - startedAt > STABLE_MS) {
                    restarts = 0;
                    setState(2, "运行正常", null);
                    refreshNotification();
                }
            } catch (Throwable ignored) {
                // 看门狗绝不能死
            }
        }
    }

    void selfHeal(String why) {
        int n = ++restarts;
        setState(1, "看门狗自愈 #" + n + "：" + why, why);
        appLog("看门狗自愈 #" + n + "：" + why + "（退避 " + (backoffMs(n) / 1000) + "s）");
        final Process old;
        synchronized (this) {
            old = child;
        }
        killProc();
        refreshNotification();
        sleep(backoffMs(n));
        awaitExit(old, 8000);
        if (!watching) return;
        if (alive()) return;
        startedAt = SystemClock.elapsedRealtime();
        startGateway();
    }

    static long backoffMs(int n) {
        long d = 2000L << Math.min(5, Math.max(0, n - 1));
        return Math.min(d, 60_000L);
    }

    static void sleep(long ms) {
        try { Thread.sleep(ms); } catch (InterruptedException e) { Thread.currentThread().interrupt(); }
    }

    void awaitExit(Process old, long maxMs) {
        if (old == null) return;
        long deadline = SystemClock.elapsedRealtime() + maxMs;
        while (SystemClock.elapsedRealtime() < deadline && old.isAlive()) {
            sleep(150);
        }
        if (old.isAlive()) {
            try {
                if (Build.VERSION.SDK_INT >= 26) old.destroyForcibly();
                else old.destroy();
            } catch (Throwable ignored) {}
            sleep(300);
        }
    }

    void restartGateway() {
        final Process old;
        synchronized (this) {
            old = child;
        }
        killProc();
        Thread t = new Thread(() -> {
            awaitExit(old, 8000);
            if (userStop) return;
            startedAt = SystemClock.elapsedRealtime();
            startGateway();
        }, "gw7-restart");
        t.setDaemon(true);
        t.start();
    }

    synchronized void startGateway() {
        if (alive()) return;
        try {
            File gwDir = new File(getFilesDir(), "gateway");
            gwDir.mkdirs();
            File dataDir = new File(gwDir, "data");
            dataDir.mkdirs();
            new File(dataDir, "stamps").mkdirs();
            File cfg = new File(dataDir, "config.json");
            if (!cfg.exists()) {
                try (FileOutputStream os = new FileOutputStream(cfg)) {
                    os.write("{\n  \"listen\": \"127.0.0.1:17864\"\n}\n".getBytes("UTF-8"));
                } catch (Throwable ignored) {}
            }
            writeDnsFile(dataDir);

            String bin = getApplicationInfo().nativeLibraryDir + "/libhub.so";
            List<String> cmd = new ArrayList<>();
            File binFile = new File(bin);
            if (binFile.canExecute()) cmd.add(bin);
            else { cmd.add("/system/bin/linker64"); cmd.add(bin); }
            cmd.add("-config");
            cmd.add(cfg.getAbsolutePath());

            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.directory(gwDir);
            pb.redirectErrorStream(true);
            child = pb.start();
            drain(child);
            appLog("网关已启动");
            if (status != 2) setState(2, "运行中", null);
            refreshNotification();
        } catch (Throwable t) {
            setState(0, "网关启动失败", t.getClass().getSimpleName() + ": " + t.getMessage());
            appLog("启动网关失败：" + t);
        }
    }

    /** 当前网络 DNS 写 data/dns.txt（Android 防火墙只放行 app → 系统 DNS 的 53）。 */
    private void writeDnsFile(File dataDir) {
        try {
            StringBuilder sb = new StringBuilder();
            ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm != null) {
                Network n = cm.getActiveNetwork();
                if (n != null) {
                    LinkProperties lp = cm.getLinkProperties(n);
                    if (lp != null) {
                        for (java.net.InetAddress a : lp.getDnsServers()) {
                            if (a != null && a.getHostAddress() != null) {
                                sb.append(a.getHostAddress()).append("\n");
                            }
                        }
                    }
                }
            }
            if (sb.length() > 0) {
                try (FileOutputStream os = new FileOutputStream(new File(dataDir, "dns.txt"))) {
                    os.write(sb.toString().getBytes("UTF-8"));
                }
            }
        } catch (Throwable ignored) {}
    }

    private void drain(Process p) {
        Thread t = new Thread(() -> {
            try (java.io.BufferedReader r = new java.io.BufferedReader(
                    new java.io.InputStreamReader(p.getInputStream()))) {
                String line;
                while ((line = r.readLine()) != null) {
                    // 网关日志落到 app.log（与 appLog 同一个文件），方便排障
                    appLog("[gw] " + line);
                }
            } catch (Throwable ignored) {}
        }, "gw7-drain");
        t.setDaemon(true);
        t.start();
    }

    static void killProc() {
        Process p = child;
        child = null;
        if (p == null) return;
        try { p.destroy(); } catch (Throwable ignored) {}
    }

    static boolean alive() {
        Process p = child;
        if (p == null) return false;
        try { return p.isAlive(); } catch (Throwable t) { return false; }
    }

    /** 端口探测：只做 150ms 连接试探 */
    static boolean portUp() {
        try (java.net.Socket s = new java.net.Socket()) {
            s.connect(new java.net.InetSocketAddress("127.0.0.1", 17864), 150);
            return true;
        } catch (Throwable t) {
            return false;
        }
    }

    /** 健康探针：拿到任何 HTTP 响应都算活着 */
    static boolean httpUp() {
        java.net.HttpURLConnection c = null;
        try {
            c = (java.net.HttpURLConnection) new java.net.URL(
                    "http://127.0.0.1:17864/healthz").openConnection();
            c.setConnectTimeout(2000);
            c.setReadTimeout(2000);
            return c.getResponseCode() > 0;
        } catch (Throwable t) {
            return false;
        } finally {
            if (c != null) c.disconnect();
        }
    }

    // ================= 通知 =================

    private void createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationChannel ch = new NotificationChannel(CHANNEL, "AgentHub 网关",
                    NotificationManager.IMPORTANCE_LOW);
            ch.setShowBadge(false);
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm != null) nm.createNotificationChannel(ch);
        }
    }

    private Notification buildNotification() {
        Notification.Builder b = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
                ? new Notification.Builder(this, CHANNEL) : new Notification.Builder(this);
        String s = (status == 2 ? "运行中 · " : (status == 0 ? "已停止 · " : "启动中 · "))
                + "127.0.0.1:17864" + (restarts > 0 ? " · 自愈 " + restarts + " 次" : "");
        return b.setSmallIcon(android.R.drawable.stat_notify_sync)
                .setContentTitle("AgentHub 网关运行中")
                .setContentText(s)
                .setOngoing(true).build();
    }

    String startForegroundCompat() {
        Notification n = buildNotification();
        try {
            if (Build.VERSION.SDK_INT >= 34) {
                try {
                    startForeground(NOTIF_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
                    return null;
                } catch (Throwable t34) { /* 退回不带类型的老调用 */ }
            }
            startForeground(NOTIF_ID, n);
            return null;
        } catch (Throwable t) {
            return "startForeground 被拒：" + t.getClass().getSimpleName();
        }
    }

    void stopForegroundCompat() {
        try { stopForeground(true); } catch (Throwable ignored) {}
    }

    void refreshNotification() {
        try {
            NotificationManager nm = (NotificationManager) getSystemService(NOTIFICATION_SERVICE);
            if (nm != null) nm.notify(NOTIF_ID, buildNotification());
        } catch (Throwable ignored) {}
    }

    @Override public void onTimeout(int startId) {
        appLog("前台服务超时被系统回收，挂 alarm 兜底");
        setState(1, "前台服务超时被系统回收", "已挂 5 分钟 alarm 兜回来自启");
        armAlarm(this);
        try { stopSelf(startId); } catch (Throwable ignored) {}
    }

    @Override public void onTimeout(int startId, int fgsType) {
        appLog("前台服务超时被系统回收（type=" + fgsType + "）");
        setState(1, "前台服务超时被系统回收", "已挂 alarm 兜回来自启");
        armAlarm(this);
        try { stopSelf(startId); } catch (Throwable ignored) {}
    }

    // ================= App 事件日志（与 wb2api appLog 同款：256KB 翻代） =================

    static File appLogFile(Context c) {
        File dir = new File(c.getFilesDir(), "logs");
        try { dir.mkdirs(); } catch (Throwable ignored) {}
        return new File(dir, "app.log");
    }

    static synchronized void appLog(Context c, String s) {
        try {
            File f = appLogFile(c);
            if (f.length() > 256 * 1024) {
                File old = new File(f.getParentFile(), "app.log.1");
                if (old.exists()) old.delete();
                if (f.renameTo(old)) f = appLogFile(c);
                else {
                    try (FileOutputStream os = new FileOutputStream(f, false)) {
                        os.write("[app] 日志翻代失败，已截断重写\n".getBytes("UTF-8"));
                    } catch (Throwable ignored) {}
                }
            }
            String ts = new java.text.SimpleDateFormat("MM-dd HH:mm:ss", java.util.Locale.US)
                    .format(new java.util.Date());
            try (Writer w = new OutputStreamWriter(new FileOutputStream(f, true), "UTF-8")) {
                w.write(ts + "  " + s + "\n");
            }
        } catch (Throwable ignored) {}
    }

    void appLog(String s) { appLog(this, s); }
}