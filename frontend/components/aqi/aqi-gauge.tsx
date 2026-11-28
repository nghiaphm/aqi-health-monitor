import { ShieldAlert, ShieldCheck } from "lucide-react";
import { getAqiMeta } from "@/lib/constants";
import { AQILevel } from "@/types/aqi";
import { AqiBadge } from "./aqi-badge";

interface AqiGaugeProps {
  aqi: number;
  level: AQILevel;
  maxScale?: number;
  thresholdAqi?: number | null;
}

export function AqiGauge({
  aqi,
  level,
  maxScale = 500,
  thresholdAqi,
}: AqiGaugeProps) {
  const meta = getAqiMeta(aqi);

  const radius = 88;
  const strokeWidth = 14;
  const normalizedRadius = radius - strokeWidth / 2;
  const circumference = normalizedRadius * 2 * Math.PI;
  const arcLength = circumference * (240 / 360);
  const clamped = Math.min(Math.max(aqi, 0), maxScale);
  const strokeDashoffset = arcLength - (clamped / maxScale) * arcLength;

  const hasThreshold = thresholdAqi !== null && thresholdAqi !== undefined;
  const isAboveThreshold = hasThreshold && aqi > thresholdAqi;

  return (
    <div className="flex flex-col items-center">
      {/* Severity Top Accent Strip */}
      <div
        className="w-full h-1.5"
        style={{ backgroundColor: meta.colorHex }}
        aria-hidden="true"
      />

      <div className="w-full px-6 pt-6 pb-5 flex flex-col items-center">
        <div className="relative w-60 h-48 flex items-center justify-center">
          <svg
            role="img"
            aria-label={`Chỉ số AQI ${aqi}, mức ${meta.label}`}
            className="w-full h-full -rotate-[210deg]"
            viewBox="0 0 200 200"
          >
            <circle
              cx="100"
              cy="100"
              r={normalizedRadius}
              fill="transparent"
              stroke="currentColor"
              strokeWidth={strokeWidth}
              strokeDasharray={`${arcLength} ${circumference}`}
              className="text-muted"
              strokeLinecap="round"
            />
            <circle
              cx="100"
              cy="100"
              r={normalizedRadius}
              fill="transparent"
              stroke={meta.colorHex}
              strokeWidth={strokeWidth}
              strokeDasharray={`${arcLength} ${circumference}`}
              style={{
                strokeDashoffset,
                transition: "stroke-dashoffset 0.6s ease-out, stroke 0.3s ease",
              }}
              strokeLinecap="round"
            />
          </svg>

          <div className="absolute inset-0 flex flex-col items-center justify-center pt-4">
            <span className="text-xs font-medium text-muted-foreground">
              Chỉ số AQI
            </span>
            <span
              className="text-6xl font-extrabold tracking-tight tabular-nums leading-none mt-1"
              style={{ color: meta.colorHex }}
            >
              {aqi}
            </span>
            <div className="mt-2">
              <AqiBadge aqi={aqi} level={level} showScore={false} />
            </div>
          </div>
        </div>

        <div className="flex justify-between w-52 text-[11px] text-muted-foreground font-medium -mt-1 tabular-nums">
          <span>0 (Tốt)</span>
          <span>500 (Nguy hại)</span>
        </div>

        {hasThreshold ? (
          <div
            className={`mt-5 w-full flex items-center justify-between gap-2 px-3.5 py-2.5 rounded-xl border text-xs ${
              isAboveThreshold
                ? "bg-destructive/10 border-destructive/25 text-destructive"
                : "bg-secondary/60 border-border text-foreground"
            }`}
          >
            <span className="inline-flex items-center gap-1.5 font-medium">
              {isAboveThreshold ? (
                <ShieldAlert className="w-4 h-4 shrink-0" />
              ) : (
                <ShieldCheck className="w-4 h-4 text-primary shrink-0" />
              )}
              {isAboveThreshold ? "Vượt ngưỡng bảo vệ" : "Trong ngưỡng an toàn"}
            </span>
            <span className="font-bold tabular-nums">
              Ngưỡng {thresholdAqi}
            </span>
          </div>
        ) : null}
      </div>
    </div>
  );
}
