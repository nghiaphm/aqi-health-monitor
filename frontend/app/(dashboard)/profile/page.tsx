"use client";

import { ShieldCheck } from "lucide-react";
import { PushSubscriptionCard } from "@/components/alerts/push-subscription-card";
import { HealthProfileForm } from "@/components/health-profile/health-profile-form";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { useAuth } from "@/store/auth-store";

export default function ProfilePage() {
  const { user, refreshUser } = useAuth();

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-2">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold tracking-tight text-foreground">
            Hồ sơ sức khỏe & Thông báo
          </h1>
          <p className="text-xs text-muted-foreground">
            Cập nhật tình trạng hô hấp, độ tuổi và cài đặt kênh nhận cảnh báo AQI.
          </p>
        </div>
        {user?.email ? (
          <span className="text-xs text-muted-foreground">{user.email}</span>
        ) : null}
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Left: Health Profile Form */}
        <div className="lg:col-span-7">
          <Card className="border shadow-xs bg-card">
            <CardHeader className="pb-4 border-b">
              <CardTitle className="text-base font-semibold">
                Thông tin sức khỏe cá nhân
              </CardTitle>
              <CardDescription className="text-xs">
                Thay đổi hồ sơ sẽ tự động cập nhật ngưỡng cảnh báo AQI phù hợp.
              </CardDescription>
            </CardHeader>
            <CardContent className="pt-6">
              <HealthProfileForm
                initialCondition={user?.health_profile?.condition_type}
                initialAgeGroup={user?.health_profile?.age_group}
                initialSensitivity={user?.health_profile?.sensitivity_level}
                submitButtonText="Lưu thay đổi"
                onSuccess={() => {
                  void refreshUser();
                }}
              />
            </CardContent>
          </Card>
        </div>

        {/* Right: Threshold Highlight + Web Push Card */}
        <div className="lg:col-span-5 space-y-5">
          {user?.alert_threshold ? (
            <Card className="border shadow-xs bg-card overflow-hidden">
              <div className="h-1.5 w-full bg-primary" aria-hidden="true" />
              <CardContent className="p-5 flex items-center justify-between gap-4">
                <div className="flex items-start gap-3">
                  <div className="w-10 h-10 rounded-xl bg-secondary text-primary flex items-center justify-center shrink-0">
                    <ShieldCheck className="w-5 h-5" />
                  </div>
                  <div className="space-y-0.5">
                    <span className="text-sm font-semibold text-foreground block">
                      Ngưỡng cảnh báo hiện tại
                    </span>
                    <p className="text-xs text-muted-foreground leading-relaxed">
                      Hệ thống gửi cảnh báo khi AQI thực tế vượt mốc này.
                    </p>
                  </div>
                </div>
                <span className="text-3xl font-extrabold text-primary tabular-nums shrink-0">
                  {user.alert_threshold.threshold_aqi}
                </span>
              </CardContent>
            </Card>
          ) : null}

          <PushSubscriptionCard />
        </div>
      </div>
    </div>
  );
}
