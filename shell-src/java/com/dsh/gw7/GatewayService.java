package com.dsh.gw7;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.Service;
import android.content.Context;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.content.Intent;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.util.Log;

import java.io.File;
import java.util.ArrayList;
import java.util.List;

/**
 * 前台服务：启动并守护单个 libhub.so（Go 网关，17864）。
 * 前台服务类型 specialUse（Android 14+ 必需，否则 startForeground 抛异常闪退）。
 */
public class GatewayService extends Service {
    private static final String TAG = "GW7.Gateway";
    private static final String CHANNEL = "gw7-gw";

    private Process child;
    private PowerManager.WakeLock wakeLock;
    private final Handler watchdog = new Handler(Looper.getMainLooper());

    private final Runnable tick = new Runnable() {
        @Override public void run() {
            try { if (child == null || !child.isAlive()) startGateway(); }
            catch (Exception e) { Log.e(TAG, "watchdog", e); }
            watchdog.postDelayed(this, 5000);
        }
    };

    @Override
    public void onCreate() {
        super.onCreate();
        createChannel();
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(1001, buildNotification(), android.content.pm.ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
        } else {
            startForeground(1001, buildNotification());
        }
        acquireWakeLock();
        startGateway();
        watchdog.postDelayed(tick, 5000);
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        acquireWakeLock();
        if (child == null || !child.isAlive()) startGateway();
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        watchdog.removeCallbacks(tick);
        if (child != null) child.destroy();
        if (wakeLock != null && wakeLock.isHeld()) wakeLock.release();
        super.onDestroy();
    }

    @Override
    public IBinder onBind(Intent intent) { return null; }

    /** 持 PARTIAL_WAKE_LOCK：后台不被系统 freezer 冻住（wb2api 靠 wakelock 常驻）。 */
    private void acquireWakeLock() {
        try {
            if (wakeLock == null) {
                PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
                if (pm != null) {
                    wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "gw7:gateway");
                    wakeLock.setReferenceCounted(false);
                }
            }
            if (wakeLock != null && !wakeLock.isHeld()) wakeLock.acquire();
        } catch (Exception e) { Log.e(TAG, "acquireWakeLock failed", e); }
    }

    private void startGateway() {
        try {
            File gwDir = new File(getFilesDir(), "gateway");
            gwDir.mkdirs();
            File dataDir = new File(gwDir, "data");
            dataDir.mkdirs();
            File stamps = new File(dataDir, "stamps");
            stamps.mkdirs();
            File cfg = new File(dataDir, "config.json");
            if (!cfg.exists()) {
                try (java.io.FileWriter fw = new java.io.FileWriter(cfg)) {
                    fw.write("{\n  \"listen\": \"127.0.0.1:17864\"\n}\n");
                } catch (Exception ignored) {}
            }

            // 当前网络 DNS 写到 data/dns.txt——Android 防火墙只放行 app → 系统 DNS 的 53，
            // Go 拿不到 ConnectivityManager，只能由本服务写文件供 libhub 读取。
            try {
                StringBuilder sb = new StringBuilder();
                ConnectivityManager cm = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
                if (cm != null) {
                    Network n = cm.getActiveNetwork();
                    if (n != null) {
                        LinkProperties lp = cm.getLinkProperties(n);
                        if (lp != null) {
                            for (java.net.InetAddress a : lp.getDnsServers()) {
                                if (a != null && a.getHostAddress() != null) sb.append(a.getHostAddress()).append("\n");
                            }
                        }
                    }
                }
                if (sb.length() > 0) {
                    try (java.io.FileWriter fw = new java.io.FileWriter(new File(dataDir, "dns.txt"))) {
                        fw.write(sb.toString());
                    }
                    Log.i(TAG, "wrote dns.txt: " + sb.toString().trim().replace("\n", ","));
                } else {
                    Log.w(TAG, "no dns servers from ConnectivityManager");
                }
            } catch (Exception e) { Log.e(TAG, "write dns.txt failed", e); }

            String bin = new File(getApplicationInfo().nativeLibraryDir, "libhub.so").getAbsolutePath();
            File binFile = new File(bin);
            List<String> cmd = new ArrayList<>();
            if (binFile.canExecute()) cmd.add(bin);
            else { cmd.add("/system/bin/linker64"); cmd.add(bin); }
            cmd.add("-config"); cmd.add(cfg.getAbsolutePath());

            ProcessBuilder pb = new ProcessBuilder(cmd);
            pb.directory(gwDir);
            pb.redirectErrorStream(true);
            child = pb.start();
            drain(child);
            Log.i(TAG, "started libhub pid cmd=" + cmd);
        } catch (Exception e) {
            Log.e(TAG, "startGateway failed", e);
        }
    }

    private void drain(Process p) {
        new Thread(() -> {
            try (java.io.BufferedReader r = new java.io.BufferedReader(new java.io.InputStreamReader(p.getInputStream()))) {
                String line;
                while ((line = r.readLine()) != null) Log.d(TAG, "[gw] " + line);
            } catch (Exception ignored) {}
        }).start();
    }

    private void createChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationChannel ch = new NotificationChannel(CHANNEL, "AgentHub 网关", NotificationManager.IMPORTANCE_LOW);
            NotificationManager nm = (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            if (nm != null) nm.createNotificationChannel(ch);
        }
    }

    private Notification buildNotification() {
        Notification.Builder b = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
            ? new Notification.Builder(this, CHANNEL) : new Notification.Builder(this);
        return b.setSmallIcon(android.R.drawable.ic_dialog_info)
            .setContentTitle("AgentHub 网关运行中")
            .setContentText("本机 :17864")
            .setOngoing(true).build();
    }
}
