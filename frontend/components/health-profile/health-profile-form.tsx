"use client";

import { useState } from "react";
import { AlertCircle, CheckCircle2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { upsertHealthProfile } from "@/lib/api/health-profile";
import { useAuth } from "@/store/auth-store";
import {
  AgeGroup,
  ConditionType,
  SensitivityLevel,
  UpsertHealthProfileResponse,
} from "@/types/health-profile";

interface HealthProfileFormProps {
  onSuccess?: (res: UpsertHealthProfileResponse) => void;
  initialCondition?: ConditionType;
  initialAgeGroup?: AgeGroup;
  initialSensitivity?: SensitivityLevel;
  submitButtonText?: string;
}

const CONDITION_OPTIONS: Array<{ value: ConditionType; label: string; desc: string }> = [
  { value: "none", label: "Không có", desc: "Không có tiền sử bệnh hô hấp" },
  { value: "asthma", label: "Hen suyễn", desc: "Khó thở, thở khò khè, hen phế quản" },
  { value: "allergic_rhinitis", label: "Viêm mũi dị ứng", desc: "Dễ kích ứng mũi xoang, hắt hơi" },
];

const AGE_OPTIONS: Array<{ value: AgeGroup; label: string; desc: string }> = [
  { value: "child", label: "Trẻ em", desc: "Dưới 18 tuổi" },
  { value: "adult", label: "Người trưởng thành", desc: "Từ 18 đến 60 tuổi" },
  { value: "elderly", label: "Người cao tuổi", desc: "Trên 60 tuổi" },
];

const SENSITIVITY_OPTIONS: Array<{ value: SensitivityLevel; label: string; desc: string }> = [
  { value: "normal", label: "Bình thường", desc: "Theo mức khuyến cáo chung" },
  { value: "high", label: "Nhạy cảm hơn", desc: "Dễ kích ứng khi bụi mịn tăng" },
];

export function HealthProfileForm({
  onSuccess,
  initialCondition = "none",
  initialAgeGroup = "adult",
  initialSensitivity = "normal",
  submitButtonText = "Lưu & Tiếp tục",
}: HealthProfileFormProps) {
  const { refreshUser } = useAuth();
  const [condition, setCondition] = useState<ConditionType>(initialCondition);
  const [ageGroup, setAgeGroup] = useState<AgeGroup>(initialAgeGroup);
  const [sensitivity, setSensitivity] = useState<SensitivityLevel>(initialSensitivity);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsSubmitting(true);
    setErrorMsg(null);

    try {
      const res = await upsertHealthProfile({
        condition_type: condition,
        age_group: ageGroup,
        sensitivity_level: sensitivity,
      });

      await refreshUser();
      if (onSuccess) onSuccess(res);
    } catch (err: unknown) {
      setErrorMsg(
        err instanceof Error
          ? err.message
          : "Không thể lưu hồ sơ sức khỏe. Vui lòng thử lại."
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="space-y-6">
      {errorMsg ? (
        <div
          role="alert"
          className="flex items-start gap-2.5 p-3.5 text-xs rounded-xl bg-destructive/10 text-destructive border border-destructive/20"
        >
          <AlertCircle className="w-4 h-4 shrink-0 mt-0.5" />
          <span>{errorMsg}</span>
        </div>
      ) : null}

      {/* 1. Condition Type */}
      <fieldset className="space-y-2.5">
        <legend className="text-sm font-semibold text-foreground">
          Tình trạng bệnh lý nền
        </legend>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          {CONDITION_OPTIONS.map((item) => {
            const isSelected = condition === item.value;
            return (
              <button
                type="button"
                key={item.value}
                aria-pressed={isSelected}
                onClick={() => setCondition(item.value)}
                className={`flex flex-col text-left p-3.5 rounded-xl border transition-colors ${
                  isSelected
                    ? "border-primary bg-secondary/70 ring-1 ring-primary/30 text-foreground"
                    : "border-border bg-card hover:bg-muted/60 text-muted-foreground hover:text-foreground"
                }`}
              >
                <div className="flex items-center justify-between w-full gap-1">
                  <span className="font-semibold text-sm text-foreground">
                    {item.label}
                  </span>
                  {isSelected ? (
                    <CheckCircle2 className="w-4 h-4 text-primary shrink-0" />
                  ) : null}
                </div>
                <span className="text-xs mt-1 text-muted-foreground leading-relaxed">
                  {item.desc}
                </span>
              </button>
            );
          })}
        </div>
      </fieldset>

      {/* 2. Age Group */}
      <fieldset className="space-y-2.5">
        <legend className="text-sm font-semibold text-foreground">
          Nhóm độ tuổi
        </legend>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          {AGE_OPTIONS.map((item) => {
            const isSelected = ageGroup === item.value;
            return (
              <button
                type="button"
                key={item.value}
                aria-pressed={isSelected}
                onClick={() => setAgeGroup(item.value)}
                className={`flex flex-col text-left p-3.5 rounded-xl border transition-colors ${
                  isSelected
                    ? "border-primary bg-secondary/70 ring-1 ring-primary/30 text-foreground"
                    : "border-border bg-card hover:bg-muted/60 text-muted-foreground hover:text-foreground"
                }`}
              >
                <div className="flex items-center justify-between w-full gap-1">
                  <span className="font-semibold text-sm text-foreground">
                    {item.label}
                  </span>
                  {isSelected ? (
                    <CheckCircle2 className="w-4 h-4 text-primary shrink-0" />
                  ) : null}
                </div>
                <span className="text-xs mt-1 text-muted-foreground leading-relaxed">
                  {item.desc}
                </span>
              </button>
            );
          })}
        </div>
      </fieldset>

      {/* 3. Sensitivity Level */}
      <fieldset className="space-y-2.5">
        <div className="flex flex-wrap items-baseline justify-between gap-1">
          <legend className="text-sm font-semibold text-foreground">
            Mức độ nhạy cảm với không khí
          </legend>
          <span className="text-xs text-muted-foreground">
            Hạ ngưỡng cảnh báo sớm hơn
          </span>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {SENSITIVITY_OPTIONS.map((item) => {
            const isSelected = sensitivity === item.value;
            return (
              <button
                type="button"
                key={item.value}
                aria-pressed={isSelected}
                onClick={() => setSensitivity(item.value)}
                className={`flex flex-col text-left p-3.5 rounded-xl border transition-colors ${
                  isSelected
                    ? "border-primary bg-secondary/70 ring-1 ring-primary/30 text-foreground"
                    : "border-border bg-card hover:bg-muted/60 text-muted-foreground hover:text-foreground"
                }`}
              >
                <div className="flex items-center justify-between w-full gap-1">
                  <span className="font-semibold text-sm text-foreground">
                    {item.label}
                  </span>
                  {isSelected ? (
                    <CheckCircle2 className="w-4 h-4 text-primary shrink-0" />
                  ) : null}
                </div>
                <span className="text-xs mt-1 text-muted-foreground leading-relaxed">
                  {item.desc}
                </span>
              </button>
            );
          })}
        </div>
      </fieldset>

      <Button type="submit" disabled={isSubmitting} className="w-full h-11 text-sm font-semibold">
        {isSubmitting ? "Đang lưu..." : submitButtonText}
      </Button>
    </form>
  );
}
