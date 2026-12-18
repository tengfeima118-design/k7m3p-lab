package com.dsh.gw7;

import android.app.Activity;
import android.app.AlarmManager;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Message;
import android.os.PowerManager;
import android.provider.Settings;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.webkit.WebChromeClient;
import android.widget.Toast;

/**
 * 面板容器：直接加载本机 17864 上项目自带的管理面板（/panel/）。
 *
 * 网关子进程刚起时还没监听，WebView 会报错；这里在 onReceivedError 里
 * 延时重试加载同一地址，不再插入任何自造页面。
 *
 * 另外负责「保活三件套」的引导（照 wb2api MainActivity.keepAliveWizard）：
 *   ① 省电白名单（忽略电池优化）—— 不进白名单 Doze 会掐网络、推后 alarm；
 *   ② 显示在其他应用上层 —— 常驻图层让系统不把本进程判成缓存态（防 freezer 的关键）；
 *   ③ 闹钟与提醒（精确 alarm）—— 兜底 alarm 在 Doze 里不被拖到 ~9 分钟。
 * 实测本机 gw7 的 wakelock 会被 Force Released 且不在 deviceidle 白名单 → 单靠
 * wakelock 挡不住冻结（wb2api 之所以没被冻，是它在白名单里 + 有常驻图层）。
 * 三项齐了之后不再打扰（SharedPreferences 记 done）。
 */
public class MainActivity extends Activity {
    static final String PANEL_URL = "http://127.0.0.1:17864/panel/";
    static final String PREF = "gw7";
    static final String KEY_WIZ_DONE = "wizard_done";
    static final String KEY_WIZ_LAST = "wizard_last_req";

    WebView wv;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        GatewayService.start(this);

        wv = new WebView(this);
        setContentView(wv);
        WebSettings s = wv.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(true);
        s.setSupportMultipleWindows(true);

        wv.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onCreateWindow(WebView view, boolean isDialog, boolean isUserGesture, Message resultMsg) {
                WebView popup = new WebView(MainActivity.this);
                popup.setWebViewClient(new WebViewClient() {
                    @Override
                    public boolean shouldOverrideUrlLoading(WebView v, String url) {
                        if (url != null) {
                            try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url))); } catch (Throwable ignored) {}
                        }
                        return true;
                    }
                });
                WebView.WebViewTransport t = (WebView.WebViewTransport) resultMsg.obj;
                t.setWebView(popup);
                resultMsg.sendToTarget();
                return true;
            }
        });
        wv.setWebViewClient(new WebViewClient() {
            @Override
            public void onReceivedError(WebView v, android.webkit.WebResourceRequest req, android.webkit.WebResourceError err) {
                if (req != null && req.isForMainFrame()) {
                    v.postDelayed(new Runnable() { public void run() { v.loadUrl(PANEL_URL); } }, 600);
                }
            }

            @Override
            public boolean shouldOverrideUrlLoading(WebView v, String url) {
                if (url == null) return false;
                if (url.startsWith("http://127.0.0.1:17864/") || url.startsWith("about:blank") || url.startsWith("data:")) return false;
                try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url))); } catch (Throwable ignored) {}
                return true;
            }
        });
        wv.loadUrl(PANEL_URL);
    }

    @Override
    protected void onResume() {
        super.onResume();
        maybeKeepAliveWizard();
    }

    // ================= 保活三件套引导 =================

    boolean exemptNow() {
        try {
            PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
            return pm != null && pm.isIgnoringBatteryOptimizations(getPackageName());
        } catch (Throwable t) { return false; }
    }

    boolean overlayOk() {
        try { return Build.VERSION.SDK_INT < 23 || Settings.canDrawOverlays(this); }
        catch (Throwable t) { return false; }
    }

    boolean exactOk() {
        try {
            if (Build.VERSION.SDK_INT < 31) return true;
            AlarmManager am = (AlarmManager) getSystemService(Context.ALARM_SERVICE);
            return am == null || am.canScheduleExactAlarms();
        } catch (Throwable t) { return true; }
    }

    /** 缺哪补哪，一次只请一项；用户回来自动继续下一项；三项齐了就不再打扰。 */
    void maybeKeepAliveWizard() {
        try {
            if (getSharedPreferences(PREF, MODE_PRIVATE).getBoolean(KEY_WIZ_DONE, false)) return;
            if (exemptNow() && overlayOk() && exactOk()) {
                getSharedPreferences(PREF, MODE_PRIVATE).edit().putBoolean(KEY_WIZ_DONE, true).apply();
                GatewayService.appLog(this, "保活三项齐：省电白名单 + 常驻图层 + 精确闹钟");
                GatewayService.start(this);
                toast("保活三项齐了 ✓");
                return;
            }
            String step = !exemptNow() ? "exempt" : (!overlayOk() ? "overlay" : "exact");
            // 同一步不重复请（用户可能是故意不给），避免每次回到前台都弹一次
            if (step.equals(getSharedPreferences(PREF, MODE_PRIVATE).getString(KEY_WIZ_LAST, ""))) return;
            getSharedPreferences(PREF, MODE_PRIVATE).edit().putString(KEY_WIZ_LAST, step).apply();

            if ("exempt".equals(step)) {
                toast("① 允许「忽略电池优化」，回来继续");
                GatewayService.appLog(this, "保活①：请求忽略电池优化");
                try {
                    startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,
                            Uri.parse("package:" + getPackageName())));
                } catch (Throwable t) {
                    try { startActivity(new Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)); }
                    catch (Throwable t2) { toast("请到 设置→电池 里允许本应用后台运行"); }
                }
            } else if ("overlay".equals(step)) {
                toast("② 开「显示在其他应用上层」→ 常驻图层防冻结");
                GatewayService.appLog(this, "保活②：请求「显示在其他应用上层」");
                try {
                    startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION,
                            Uri.parse("package:" + getPackageName())));
                } catch (Throwable t) {
                    try { startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION)); }
                    catch (Throwable t2) { toast("请到 设置→应用→特殊权限 里开「显示在其他应用上层」"); }
                }
            } else {
                toast("③ 允许「闹钟与提醒」→ 兜底 alarm 才精确");
                GatewayService.appLog(this, "保活③：请求「闹钟与提醒」");
                try {
                    startActivity(new Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM,
                            Uri.parse("package:" + getPackageName())));
                } catch (Throwable t) { toast("请到 设置→应用→特殊权限 里允许「闹钟与提醒」"); }
            }
        } catch (Throwable ignored) {}
    }

    void toast(String s) {
        try { Toast.makeText(this, s, Toast.LENGTH_SHORT).show(); } catch (Throwable ignored) {}
    }

    @Override
    public void onBackPressed() { finish(); }

    @Override
    protected void onDestroy() {
        try { if (wv != null) { wv.destroy(); wv = null; } } catch (Throwable ignored) {}
        super.onDestroy();
    }
}