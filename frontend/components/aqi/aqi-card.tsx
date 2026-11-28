import { CheckCircle2, ShieldAlert, Wind } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { CurrentAQIResponse } from "@/types/aqi";

interface AqiCardProps {
  data: CurrentAQIResponse;
}

export function AqiCard({ data }: AqiCardProps) {
  const { reading, advice } = data;

  const pollutantItems = [
    {
      key: "PM2.5",
      value: reading.pollutants.pm25,
      unit: "µg/m³",
      isDominant: reading.dominant_pollutant === "pm25",
    },
    {
      key: "PM10",
      value: reading.pollutants.pm10,
      unit: "µg/m³",
      isDominant: reading.dominant_pollutant === "pm10",
    },
    {
      key: "O₃",
      value: reading.pollutants.o3,
      unit: "ppb",
      isDominant: reading.dominant_pollutant === "o3",
    },
    {
      key: "NO₂",
      value: reading.pollutants.no2,
      unit: "ppb",
      isDominant: reading.dominant_pollutant === "no2",
    },
    {
      key: "SO₂",
      value: reading.pollutants.so2,
      unit: "ppb",
      isDominant: reading.dominant_pollutant === "so2",
    },
    {
      key: "CO",
      value: reading.pollutants.co,
      unit: "ppm",
      isDominant: reading.dominant_pollutant === "co",
    },
  ];

  return (
    <div className="space-y-5">
      {/* Personalized Health Advice */}
      <Card className="border shadow-xs bg-card">
        <CardHeader className="py-3.5 px-5 border-b">
          <CardTitle className="text-sm font-semibold flex items-center gap-2 text-foreground">
            <ShieldAlert className="w-4 h-4 text-primary shrink-0" />
            Khuyến nghị sức khỏe dành cho bạn
          </CardTitle>
        </CardHeader>
        <CardContent className="p-5 space-y-4">
          <p className="text-sm font-medium leading-relaxed text-foreground">
            {advice.summary}
          </p>

          <div className="space-y-2.5 pt-3 border-t border-border">
            <h3 className="text-xs font-semibold text-muted-foreground">
              Hành động nên thực hiện
            </h3>
            <ul className="space-y-2">
              {advice.actions.map((act, idx) => (
                <li
                  key={idx}
                  className="flex items-start gap-2.5 text-sm text-foreground leading-relaxed"
                >
                  <CheckCircle2 className="w-4 h-4 text-primary mt-0.5 shrink-0" />
                  <span>{act}</span>
                </li>
              ))}
            </ul>
          </div>
        </CardContent>
      </Card>

      {/* 6 Pollutants Grid */}
      <Card className="border shadow-xs bg-card">
        <CardHeader className="py-3.5 px-5 border-b">
          <CardTitle className="text-sm font-semibold flex items-center gap-2 text-foreground">
            <Wind className="w-4 h-4 text-primary shrink-0" />
            Chi tiết 6 chỉ số ô nhiễm
          </CardTitle>
        </CardHeader>
        <CardContent className="p-4 grid grid-cols-2 sm:grid-cols-3 gap-3">
          {pollutantItems.map((p) => (
            <div
              key={p.key}
              className={`p-3 rounded-xl border flex flex-col justify-between ${
                p.isDominant
                  ? "bg-secondary/70 border-primary/40 ring-1 ring-primary/15"
                  : "bg-background/70 border-border"
              }`}
            >
              <div className="flex items-center justify-between gap-1">
                <span className="text-xs font-semibold text-foreground">
                  {p.key}
                </span>
                {p.isDominant ? (
                  <span className="text-[10px] bg-primary text-primary-foreground px-1.5 py-0.5 rounded font-semibold">
                    Chính
                  </span>
                ) : null}
              </div>
              <div className="mt-2 flex items-baseline gap-1">
                <span className="text-xl font-bold text-foreground tabular-nums">
                  {p.value !== null && p.value !== undefined ? p.value : "—"}
                </span>
                <span className="text-[11px] text-muted-foreground">
                  {p.unit}
                </span>
              </div>
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  );
}
