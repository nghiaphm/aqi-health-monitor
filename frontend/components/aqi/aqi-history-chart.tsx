"use client";

import { format } from "date-fns";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ReferenceArea,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
  type TooltipContentProps,
} from "recharts";
import { AQI_LEVELS, getAqiMeta } from "@/lib/constants";
import { AQILevel, HistoryPoint, HistoryRange } from "@/types/aqi";
import { AqiBadge } from "./aqi-badge";

interface AqiHistoryChartProps {
  points: HistoryPoint[];
  range: HistoryRange;
  thresholdAqi?: number | null;
}

interface ChartPoint extends HistoryPoint {
  shortLabel: string;
  fullLabel: string;
}

const ORDERED_LEVELS: AQILevel[] = [
  "good",
  "moderate",
  "unhealthy_sensitive",
  "unhealthy",
  "very_unhealthy",
  "hazardous",
];

function renderCustomTooltip(props: TooltipContentProps) {
  const { active, payload } = props;
  if (!active || !payload || payload.length === 0) {
    return null;
  }

  const entry = payload[0]?.payload as ChartPoint | undefined;
  if (!entry) {
    return null;
  }

  return (
    <div className="rounded-lg border bg-popover/95 px-3 py-2.5 shadow-md backdrop-blur-xs text-xs space-y-1.5">
      <p className="font-medium text-muted-foreground">{entry.fullLabel}</p>
      <div className="flex items-center gap-2">
        <AqiBadge aqi={entry.avg_aqi} level={entry.level} />
      </div>
      <div className="flex items-center gap-3 text-[11px] text-muted-foreground pt-0.5">
        <span>
          Thấp nhất: <strong className="text-foreground">{entry.min_aqi}</strong>
        </span>
        <span>
          Cao nhất: <strong className="text-foreground">{entry.max_aqi}</strong>
        </span>
        <span>· {entry.sample_count} mẫu</span>
      </div>
    </div>
  );
}

interface CustomDotProps {
  cx?: number;
  cy?: number;
  payload?: ChartPoint;
}

function ColoredAqiDot({ cx, cy, payload }: CustomDotProps) {
  if (cx === undefined || cy === undefined || !payload) {
    return null;
  }
  const meta = getAqiMeta(payload.avg_aqi);
  return (
    <circle
      cx={cx}
      cy={cy}
      r={4}
      fill={meta.colorHex}
      stroke="var(--background)"
      strokeWidth={1.5}
    />
  );
}

export function AqiHistoryChart({
  points,
  range,
  thresholdAqi,
}: AqiHistoryChartProps) {
  const data: ChartPoint[] = points.map((pt) => {
    const dt = new Date(pt.bucket_start);
    return {
      ...pt,
      shortLabel: range === "7d" ? format(dt, "dd/MM HH:mm") : format(dt, "dd/MM"),
      fullLabel: format(dt, "dd/MM/yyyy HH:mm"),
    };
  });

  const maxObserved = points.reduce((acc, pt) => Math.max(acc, pt.max_aqi, pt.avg_aqi), 0);
  const rawUpper = Math.max(maxObserved, thresholdAqi ?? 0, 100);
  const yMax = Math.min(500, Math.ceil((rawUpper + 25) / 50) * 50);

  return (
    <div className="space-y-4">
      <div className="w-full h-80">
        <ResponsiveContainer width="100%" height={320} minWidth={0}>
          <AreaChart data={data} margin={{ top: 12, right: 16, left: -12, bottom: 4 }}>
            <defs>
              <linearGradient id="aqiHistoryFill" x1="0" y1="0" x2="0" y2="1">
                <stop offset="5%" stopColor="var(--foreground)" stopOpacity={0.18} />
                <stop offset="95%" stopColor="var(--foreground)" stopOpacity={0.02} />
              </linearGradient>
            </defs>

            {ORDERED_LEVELS.map((lvl) => {
              const meta = AQI_LEVELS[lvl];
              const bandLow = lvl === "good" ? 0 : meta.min - 1;
              const bandHigh = Math.min(meta.max, yMax);
              if (bandLow >= yMax || bandHigh <= bandLow) {
                return null;
              }
              return (
                <ReferenceArea
                  key={lvl}
                  y1={bandLow}
                  y2={bandHigh}
                  fill={meta.colorHex}
                  fillOpacity={0.07}
                  ifOverflow="hidden"
                />
              );
            })}

            <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" vertical={false} />

            <XAxis
              dataKey="shortLabel"
              tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
              tickLine={false}
              axisLine={{ stroke: "var(--border)" }}
              minTickGap={24}
            />

            <YAxis
              domain={[0, yMax]}
              tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
              tickLine={false}
              axisLine={false}
            />

            {thresholdAqi !== null && thresholdAqi !== undefined && thresholdAqi <= yMax && (
              <ReferenceLine
                y={thresholdAqi}
                stroke="var(--destructive)"
                strokeDasharray="4 4"
                strokeWidth={1.5}
                label={{
                  value: `Ngưỡng cảnh báo (${thresholdAqi})`,
                  position: "insideTopRight",
                  fill: "var(--destructive)",
                  fontSize: 11,
                }}
              />
            )}

            <Tooltip content={renderCustomTooltip} />

            <Area
              type="monotone"
              dataKey="avg_aqi"
              stroke="var(--foreground)"
              strokeWidth={2}
              fill="url(#aqiHistoryFill)"
              dot={<ColoredAqiDot />}
              activeDot={{ r: 6, strokeWidth: 2, stroke: "var(--background)" }}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>

      {/* Legend sử dụng đúng AQI design tokens */}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 pt-2 border-t text-[11px] text-muted-foreground">
        {ORDERED_LEVELS.map((lvl) => {
          const meta = AQI_LEVELS[lvl];
          return (
            <span key={lvl} className="inline-flex items-center gap-1.5">
              <span
                className="w-2.5 h-2.5 rounded-full shrink-0"
                style={{ backgroundColor: meta.colorHex }}
              />
              <span>
                {meta.label} ({meta.min}–{meta.max})
              </span>
            </span>
          );
        })}
      </div>
    </div>
  );
}
