package com.dsh.gw7;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/**
 * 开机 / 覆盖安装后自启（照 wb2api BootReceiver）。
 * 用户主动点过停止（user_stop=true）就不拉起 —— 尊重用户的停止意图。
 */
public class BootReceiver extends BroadcastReceiver {
    @Override public void onReceive(Context ctx, Intent intent) {
        if (intent == null) return;
        String a = intent.getAction();
        if (!Intent.ACTION_BOOT_COMPLETED.equals(a)
                && !Intent.ACTION_MY_PACKAGE_REPLACED.equals(a)) return;
        try {
            boolean userStopped = ctx.getSharedPreferences(GatewayService.PREF, Context.MODE_PRIVATE)
                    .getBoolean("user_stop", false);
            if (userStopped) {
                GatewayService.appLog(ctx, "开机自启跳过：用户已主动停止");
                return;
            }
        } catch (Throwable ignored) {}
        GatewayService.appLog(ctx, "开机/升级自启 → 拉起服务");
        GatewayService.start(ctx);
    }
}