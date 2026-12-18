package com.dsh.gw7;

import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.os.Build;

/**
 * 看门狗第五层：JobScheduler 周期兜底（照 wb2api ReviveJobService）。
 *
 * alarm 和 job 是两套互不相干的调度机制：alarm 在 Doze 里会被拖，
 * job 走系统维护窗口且 setPersisted(true) 让它**重启手机之后**依然被系统记着。
 * 用户主动点停止后不再拉起（user_stop 标记）。
 */
public class ReviveJobService extends JobService {
    static final int JOB_ID = 0x7B2B;
    static final long PERIOD_MS = 15 * 60_000L; // Android 8+ 周期任务最小 15 分钟

    static void schedule(Context c) {
        try {
            JobScheduler js = (JobScheduler) c.getSystemService(Context.JOB_SCHEDULER_SERVICE);
            if (js == null) return;
            for (JobInfo j : js.getAllPendingJobs()) if (j.getId() == JOB_ID) return;
            JobInfo.Builder b = new JobInfo.Builder(JOB_ID, new ComponentName(c, ReviveJobService.class))
                    .setPersisted(true)
                    .setPeriodic(PERIOD_MS);
            b.setBackoffCriteria(6 * 60_000L, JobInfo.BACKOFF_POLICY_EXPONENTIAL);
            js.schedule(b.build());
            GatewayService.appLog(c, "JobScheduler 兜底已排（15 分钟周期，重启手机仍在）");
        } catch (Throwable ignored) {}
    }

    static void cancel(Context c) {
        try {
            JobScheduler js = (JobScheduler) c.getSystemService(Context.JOB_SCHEDULER_SERVICE);
            if (js != null) js.cancel(JOB_ID);
            GatewayService.appLog(c, "JobScheduler 兜底已取消（用户主动停止）");
        } catch (Throwable ignored) {}
    }

    @Override public boolean onStartJob(final JobParameters p) {
        new Thread(() -> {
            try {
                boolean userStopped;
                try {
                    userStopped = getSharedPreferences(GatewayService.PREF, MODE_PRIVATE)
                            .getBoolean("user_stop", false);
                } catch (Throwable t) {
                    userStopped = false;
                }
                if (userStopped) {
                    GatewayService.appLog(ReviveJobService.this, "JobScheduler 触发：用户已主动停止，不拉起");
                    return;
                }
                boolean up = GatewayService.portUp();
                GatewayService.appLog(ReviveJobService.this,
                        "JobScheduler 触发：17864 " + (up ? "在服务，不打扰" : "不在 → 拉起服务"));
                if (!up) {
                    try {
                        Intent i = new Intent(ReviveJobService.this, GatewayService.class);
                        if (Build.VERSION.SDK_INT >= 26) startForegroundService(i);
                        else startService(i);
                    } catch (Throwable t) {
                        try { startService(new Intent(ReviveJobService.this, GatewayService.class)); }
                        catch (Throwable t2) {
                            GatewayService.appLog(ReviveJobService.this, "JobScheduler 拉起失败：" + t2);
                        }
                    }
                }
            } catch (Throwable ignored) {
            } finally {
                jobFinished(p, false);
            }
        }, "gw7-revive-job").start();
        return true;
    }

    @Override public boolean onStopJob(JobParameters p) { return true; }
}