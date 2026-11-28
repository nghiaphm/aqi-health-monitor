"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import dynamic from "next/dynamic";
import Link from "next/link";
import {
  AlertTriangle,
  Compass,
  Home,
  LineChart as LineChartIcon,
  MapPin,
  RefreshCw,
} from "lucide-react";
import { AqiBadge } from "@/components/aqi/aqi-badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { getAQIHistory } from "@/lib/api/aqi";
import { ApiError } from "@/lib/api/client";
import { useAuth } from "@/store/auth-store";
import { HistoryAQIResponse, HistoryRange } from "@/types/aqi";

const AqiHistoryChart = dynamic(
  () =>
    import("@/components/aqi/aqi-history-chart").then(
      (mod) => mod.AqiHistoryChart
    ),
  {
    ssr: false,
    loading: () => <Skeleton className="w-full h-80 rounded-xl" />,
  }
);

export default function HistoryPage() {
  const { user, needsOnboarding } = useAuth();

  const [range, setRange] = useState<HistoryRange>("7d");
  const [selectedLocationId, setSelectedLocationId] = useState<string | undefined>(undefined);
  const [historyData, setHistoryData] = useState<HistoryAQIResponse | null>(null);
  const [isLoadingHistory, setIsLoadingHistory] = useState<boolean>(true);
  const [error, setError] = useState<ApiError | null>(null);

  const toApiError = (err: unknown): ApiError => {
    if (err instanceof ApiError) return err;
    return new ApiError(
      500,
      "INTERNAL_ERROR",
      err instanceof Error ? err.message : "Không thể kết nối đến máy chủ."
    );
  };

  const fetchHistory = useCallback(async (targetRange: HistoryRange, locId?: string) => {
    setIsLoadingHistory(true);
    setError(null);
    try {
      const data = await getAQIHistory({ range: targetRange, locationId: locId });
      setHistoryData(data);
    } catch (err: unknown) {
      setHistoryData(null);
      setError(toApiError(err));
    } finally {
      setIsLoadingHistory(false);
    }
  }, []);

  useEffect(() => {
    let cancelled = false;

    if (user && !needsOnboarding) {
      async function load() {
        try {
          const data = await getAQIHistory({ range, locationId: selectedLocationId });
          if (!cancelled) {
            setHistoryData(data);
            setError(null);
            setIsLoadingHistory(false);
          }
        } catch (err: unknown) {
          if (!cancelled) {
            setHistoryData(null);
            setError(toApiError(err));
            setIsLoadingHistory(false);
          }
        }
      }

      void load();
    }

    return () => {
      cancelled = true;
    };
  }, [user, needsOnboarding, range, selectedLocationId]);

  const summary = useMemo(() => {
    const pts = historyData?.points || [];
    if (pts.length === 0) return null;
    const avg = Math.round(pts.reduce((sum, p) => sum + p.avg_aqi, 0) / pts.length);
    const min = pts.reduce((m, p) => Math.min(m, p.min_aqi), pts[0].min_aqi);
    const max = pts.reduce((m, p) => Math.max(m, p.max_aqi), pts[0].max_aqi);
    return { avg, min, max, count: pts.length };
  }, [historyData]);

  const userLocations = user?.locations || [];

  return (
    <div className="space-y-6">
      {/* Page Header + Controls */}
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold tracking-tight text-foreground">
            Lịch sử chỉ số AQI
          </h1>
          <p className="text-xs text-muted-foreground">
            {historyData?.station
              ? `Trạm gần nhất: ${historyData.station.name} (cách ${(historyData.station.distance_m / 1000).toFixed(1)} km)`
              : "Theo dõi diễn biến chất lượng không khí trong 7 ngày hoặc 30 ngày gần nhất."}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {userLocations.length > 0 ? (
            <div
              role="group"
              aria-label="Chọn vị trí theo dõi"
              className="inline-flex items-center gap-1 bg-muted p-1 rounded-xl text-xs"
            >
              {userLocations.map((loc) => {
                const isCurrent =
                  (selectedLocationId === undefined && loc.label === "current") ||
                  selectedLocationId === loc.id;
                return (
                  <button
                    key={loc.id}
                    type="button"
                    aria-pressed={isCurrent}
                    onClick={() => {
                      setIsLoadingHistory(true);
                      setSelectedLocationId(loc.id);
                    }}
                    className={`flex items-center gap-1.5 px-3 py-1.5 rounded-lg font-medium transition-colors ${
                      isCurrent
                        ? "bg-card text-foreground shadow-xs font-semibold"
                        : "text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    {loc.label === "home" ? (
                      <Home className="w-3.5 h-3.5" />
                    ) : (
                      <MapPin className="w-3.5 h-3.5" />
                    )}
                    <span>{loc.label === "home" ? "Nhà riêng" : "Hiện tại"}</span>
                  </button>
                );
              })}
            </div>
          ) : null}

          <div
            role="group"
            aria-label="Chọn khoảng thời gian"
            className="inline-flex items-center gap-1 bg-muted p-1 rounded-xl text-xs"
          >
            {(["7d", "30d"] as HistoryRange[]).map((option) => {
              const active = range === option;
              return (
                <button
                  key={option}
                  type="button"
                  onClick={() => {
                    setIsLoadingHistory(true);
                    setRange(option);
                  }}
                  aria-pressed={active}
                  className={`px-3 py-1.5 rounded-lg font-medium transition-colors ${
                    active
                      ? "bg-card text-foreground shadow-xs font-semibold"
                      : "text-muted-foreground hover:text-foreground"
                  }`}
                >
                  {option === "7d" ? "7 ngày" : "30 ngày"}
                </button>
              );
            })}
          </div>

          <Button
            variant="outline"
            size="sm"
            onClick={() => void fetchHistory(range, selectedLocationId)}
            disabled={isLoadingHistory}
            className="h-9 gap-1.5 bg-card"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${isLoadingHistory ? "animate-spin" : ""}`} />
            <span className="hidden sm:inline">Làm mới</span>
          </Button>
        </div>
      </div>

      {/* Loading State */}
      {isLoadingHistory && !historyData ? (
        <Card className="p-12 text-center border shadow-xs space-y-4">
          <div className="w-12 h-12 rounded-2xl bg-secondary text-primary flex items-center justify-center mx-auto">
            <RefreshCw className="w-5 h-5 animate-spin" />
          </div>
          <p className="text-sm font-medium text-muted-foreground">
            Đang tải dữ liệu lịch sử AQI...
          </p>
        </Card>
      ) : null}

      {/* Error States */}
      {!isLoadingHistory && error ? (
        <Card className="border shadow-xs p-8 text-center space-y-4">
          <div className="w-12 h-12 rounded-2xl bg-destructive/10 text-destructive flex items-center justify-center mx-auto">
            <AlertTriangle className="w-6 h-6" />
          </div>

          {error.code === "LOCATION_NOT_FOUND" ? (
            <div className="space-y-3">
              <h2 className="font-bold text-base text-foreground">
                Bạn chưa thiết lập vị trí theo dõi
              </h2>
              <p className="text-xs text-muted-foreground max-w-sm mx-auto">
                Hệ thống cần tọa độ của bạn để xác định trạm quan trắc gần nhất và tổng hợp lịch sử AQI.
              </p>
              <div className="pt-2">
                <Link href="/locations">
                  <Button size="sm" className="gap-1.5 h-9">
                    <Compass className="w-4 h-4" />
                    Thiết lập vị trí ngay
                  </Button>
                </Link>
              </div>
            </div>
          ) : error.code === "NO_STATION_COVERAGE" ? (
            <div className="space-y-2">
              <h2 className="font-bold text-base text-foreground">
                Ngoài vùng phủ sóng quan trắc
              </h2>
              <p className="text-xs text-muted-foreground max-w-sm mx-auto">
                Hiện chưa có trạm quan trắc không khí hoạt động trong bán kính 20 km quanh vị trí này.
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              <h2 className="font-bold text-base text-foreground">
                Không thể tải dữ liệu lịch sử
              </h2>
              <p className="text-xs text-muted-foreground max-w-sm mx-auto">
                {error.message}
              </p>
              <Button
                size="sm"
                variant="outline"
                onClick={() => void fetchHistory(range, selectedLocationId)}
              >
                Thử lại
              </Button>
            </div>
          )}
        </Card>
      ) : null}

      {/* Empty State (Flow 6: không vẽ biểu đồ trống gây hiểu lầm) */}
      {!isLoadingHistory && !error && historyData && historyData.points.length === 0 ? (
        <Card className="p-12 text-center border shadow-xs space-y-3">
          <div className="w-12 h-12 rounded-2xl bg-muted flex items-center justify-center mx-auto text-muted-foreground">
            <LineChartIcon className="w-6 h-6" />
          </div>
          <h2 className="font-semibold text-sm text-foreground">
            Chưa có dữ liệu trong {range === "7d" ? "7 ngày" : "30 ngày"} qua
          </h2>
          <p className="text-xs text-muted-foreground max-w-sm mx-auto leading-relaxed">
            Trạm {historyData.station.name} chưa ghi nhận số liệu đo trong khoảng thời gian đã chọn.
            Bạn có thể thử chuyển sang khoảng thời gian khác hoặc kiểm tra lại sau.
          </p>
        </Card>
      ) : null}

      {/* Populated Chart & Summary */}
      {!error && historyData && historyData.points.length > 0 && summary ? (
        <div className="space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <Card className="p-4 border shadow-xs bg-card space-y-2">
              <p className="text-xs font-medium text-muted-foreground">
                AQI trung bình
              </p>
              <AqiBadge aqi={summary.avg} />
            </Card>
            <Card className="p-4 border shadow-xs bg-card space-y-2">
              <p className="text-xs font-medium text-muted-foreground">
                Đỉnh cao nhất
              </p>
              <AqiBadge aqi={summary.max} />
            </Card>
            <Card className="p-4 border shadow-xs bg-card space-y-2">
              <p className="text-xs font-medium text-muted-foreground">
                Thấp nhất
              </p>
              <AqiBadge aqi={summary.min} />
            </Card>
          </div>

          <Card className="p-5 border shadow-xs bg-card space-y-4">
            <div>
              <h2 className="text-sm font-semibold text-foreground">
                Xu hướng AQI ({range === "7d" ? "7 ngày · gộp mỗi 6 giờ" : "30 ngày · gộp theo ngày"})
              </h2>
              <p className="text-xs text-muted-foreground mt-0.5 tabular-nums">
                Hiển thị {summary.count} mốc thời gian có dữ liệu đo tại {historyData.station.name}
              </p>
            </div>

            <AqiHistoryChart
              points={historyData.points}
              range={historyData.range}
              thresholdAqi={user?.alert_threshold?.threshold_aqi}
            />
          </Card>
        </div>
      ) : null}
    </div>
  );
}
