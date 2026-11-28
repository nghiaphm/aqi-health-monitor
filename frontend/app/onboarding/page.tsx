"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Check, Wind } from "lucide-react";
import { HealthProfileForm } from "@/components/health-profile/health-profile-form";
import { LocationPicker } from "@/components/locations/location-picker";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { useAuth } from "@/store/auth-store";

export default function OnboardingPage() {
  const router = useRouter();
  const { user, isLoading } = useAuth();
  const [currentStep, setCurrentStep] = useState<1 | 2>(1);

  useEffect(() => {
    if (!isLoading && user?.health_profile && user.locations && user.locations.length > 0) {
      router.push("/dashboard");
    }
  }, [user, isLoading, router]);

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background">
        <div className="flex flex-col items-center gap-3">
          <div className="w-11 h-11 rounded-2xl bg-secondary text-primary flex items-center justify-center">
            <Wind className="w-5 h-5 animate-spin" />
          </div>
          <span className="text-sm text-muted-foreground">Đang tải thông tin...</span>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen flex flex-col justify-center py-10 px-4 sm:px-6 bg-background">
      <div className="mx-auto w-full max-w-xl space-y-6">
        <div className="flex justify-center items-center gap-2.5">
          <div className="w-9 h-9 rounded-xl bg-primary text-primary-foreground flex items-center justify-center shadow-xs">
            <Wind className="w-5 h-5" />
          </div>
          <span className="font-bold text-lg tracking-tight">AQI Health Monitor</span>
        </div>

        {/* 2-Step Sequence Stepper */}
        <ol className="flex items-center justify-center gap-4" aria-label="Các bước thiết lập">
          <li className="flex items-center gap-2">
            <span
              className={`w-7 h-7 rounded-full flex items-center justify-center text-xs font-bold ${
                currentStep === 1
                  ? "bg-primary text-primary-foreground"
                  : "bg-secondary text-primary"
              }`}
            >
              {currentStep > 1 ? <Check className="w-4 h-4" /> : "1"}
            </span>
            <span
              className={`text-xs font-semibold ${
                currentStep === 1 ? "text-foreground" : "text-muted-foreground"
              }`}
            >
              Hồ sơ sức khỏe
            </span>
          </li>

          <li aria-hidden="true" className="w-10 h-px bg-border" />

          <li className="flex items-center gap-2">
            <span
              className={`w-7 h-7 rounded-full flex items-center justify-center text-xs font-bold ${
                currentStep === 2
                  ? "bg-primary text-primary-foreground"
                  : "bg-muted text-muted-foreground"
              }`}
            >
              2
            </span>
            <span
              className={`text-xs font-semibold ${
                currentStep === 2 ? "text-foreground" : "text-muted-foreground"
              }`}
            >
              Vị trí quan trắc
            </span>
          </li>
        </ol>

        <Card className="shadow-sm border bg-card">
          <CardHeader className="text-center pb-4 border-b">
            <CardTitle className="text-xl font-bold tracking-tight">
              {currentStep === 1
                ? "Thiết lập hồ sơ sức khỏe cá nhân"
                : "Chọn vị trí để theo dõi không khí"}
            </CardTitle>
            <CardDescription className="text-xs leading-relaxed">
              {currentStep === 1
                ? "Giúp hệ thống xác định ngưỡng AQI cảnh báo phù hợp với thể trạng hô hấp của bạn."
                : "Kết nối trạm quan trắc không khí gần nhất trong bán kính 20 km."}
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-6">
            {currentStep === 1 ? (
              <HealthProfileForm
                onSuccess={() => setCurrentStep(2)}
                initialCondition={user?.health_profile?.condition_type}
                initialAgeGroup={user?.health_profile?.age_group}
                initialSensitivity={user?.health_profile?.sensitivity_level}
              />
            ) : (
              <LocationPicker
                onSuccess={() => router.push("/dashboard")}
                onSkip={() => router.push("/dashboard")}
              />
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
