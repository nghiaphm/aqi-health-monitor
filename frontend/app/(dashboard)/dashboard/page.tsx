"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  Bell,
  Clock,
  Compass,
  Home,
  LineChart,
  MapPin,
  RefreshCw,
} from "lucide-react";
import { AqiCard } from "@/components/aqi/aqi-card";
import { AqiGauge } from "@/components/aqi/aqi-gauge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { getCurrentAQI } from "@/lib/api/aqi";
import { ApiError } from "@/lib/api/client";
import { useAuth } from "@/store/auth-store";
import { CurrentAQIResponse } from "@/types/aqi";

function formatMeasuredAt(iso: string): string {
  try {
    return new Intl.DateTimeFormat("vi-VN", {
      hour: "2-digit",
      minute: "2-digit",
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      timeZone: "Asia/Ho_Chi_Minh",
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

export default function DashboardPage() {
  const { user, needsOnboarding } = useAuth();

  const [selectedLocationId, setSelectedLocationId] = useState<string | undefined>(undefined);
  const [aqiData, setAqiData] = useState<CurrentAQIResponse | null>(null);
  const [isLoadingAQI, setIsLoadingAQI] = useState<boolean>(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [isFreshnessWarning, setIsFreshnessWarning] = useState<boolean>(false);

  const checkFreshness = useCallback((measuredAtStr: string) => {
    try {
      const measuredAt = new Date(measuredAtStr).getTime();
      const diffHours = (Date.now() - measuredAt) / (1000 * 60 * 60);
      setIsFreshnessWarning(diffHours >= 2);
    } catch {
      setIsFreshnessWarning(false);
    }
  }, []);

  const toApiError = (err: unknown): ApiError => {
    if (err instanceof ApiError) return err;
    return new ApiError(
      500,
      "INTERNAL_ERROR",
      err instanceof Error ? err.message : "Không thể kết nối đến máy chủ."
    );
  };

  const fetchAQI = useCallback(
    async (locId?: string) => {
      setIsLoadingAQI(true);
      setError(null);
      try {
        const data = await getCurrentAQI(locId);
        setAqiData(data);
        checkFreshness(data.reading.measured_at);
      } catch (err: unknown) {
        setAqiData(null);
        setError(toApiError(err));
      } finally {
        setIsLoadingAQI(false);
      }
    },
    [checkFreshness]
  );

  useEffect(() => {
    let cancelled = false;

    if (user && !needsOnboarding) {
      async function load() {
        try {
          const data = await getCurrentAQI(selectedLocationId);
          if (!cancelled) {
            setAqiData(data);
            const measuredAt = new Date(data.reading.measured_at).getTime();
            const diffHours = (Date.now() - measuredAt) / (1000 * 60 * 60);
            setIsFreshnessWarning(!isNaN(diffHours) && diffHours >= 2);
            setError(null);
            setIsLoadingAQI(false);
          }
        } catch (err: unknown) {
          if (!cancelled) {
            setAqiData(null);
            setError(toApiError(err));
            setIsLoadingAQI(false);
          }
        }
      }

      void load();
    }

    return () => {
      cancelled = true;
    };
  }, [user, needsOnboarding, selectedLocationId]);

  const userLocations = user?.locations || [];

  return (
    <div className="space-y-6">
      {/* Page Header + Location Switcher + Refresh */}
      <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-4">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold tracking-tight text-foreground">
            Tổng quan chất lượng không khí
          </h1>
          {aqiData ? (
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
              <span className="inline-flex items-center gap-1.5">
                <MapPin className="w-3.5 h-3.5 text-primary shrink-0" />
                <span>
                  Trạm đo: <strong className="text-foreground">{aqiData.station.name}</strong>
                  {aqiData.station.city ? ` (${aqiData.station.city})` : ""} · cách{" "}
                  {aqiData.station.distance_m >= 1000
                    ? `${(aqiData.station.distance_m / 1000).toFixed(1)} km`
                    : `${aqiData.station.distance_m} m`}
                </span>
              </span>
              <span className="inline-flex items-center gap-1 tabular-nums">
                <Clock className="w-3.5 h-3.5 shrink-0" />
                <span>Đo lúc {formatMeasuredAt(aqiData.reading.measured_at)}</span>
              </span>
            </div>
          ) : (
            <p className="text-xs text-muted-foreground">
              Theo dõi chỉ số AQI hiện tại và khuyến nghị bảo vệ hô hấp theo hồ sơ của bạn.
            </p>
          )}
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
                      setIsLoadingAQI(true);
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

          <Button
            variant="outline"
            size="sm"
            onClick={() => void fetchAQI(selectedLocationId)}
            disabled={isLoadingAQI}
            className="h-9 gap-1.5 bg-card"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${isLoadingAQI ? "animate-spin" : ""}`} />
            <span>Làm mới</span>
          </Button>
        </div>
      </div>

      {/* Warning Banner: Freshness >= 2h */}
      {isFreshnessWarning ? (
        <div
          role="status"
          className="flex items-start gap-3 p-4 rounded-xl border border-amber-500/30 bg-amber-500/10 text-amber-900 dark:text-amber-200 text-xs"
        >
          <AlertTriangle className="w-4 h-4 shrink-0 text-amber-600 dark:text-amber-400 mt-0.5" />
          <div className="space-y-0.5">
            <p className="font-semibold">Dữ liệu có thể chưa hoàn toàn mới</p>
            <p className="opacity-90">
              Bản ghi đo từ trạm quan trắc đã cách đây hơn 2 giờ. Số liệu có thể chưa cập nhật kịp biến động không khí gần nhất.
            </p>
          </div>
        </div>
      ) : null}

      {/* Loading State */}
      {isLoadingAQI && !aqiData ? (
        <Card className="p-12 text-center border shadow-xs space-y-4">
          <div className="w-12 h-12 rounded-2xl bg-secondary text-primary flex items-center justify-center mx-auto">
            <RefreshCw className="w-5 h-5 animate-spin" />
          </div>
          <p className="text-sm font-medium text-muted-foreground">
            Đang cập nhật chỉ số chất lượng không khí...
          </p>
        </Card>
      ) : null}

      {/* Error States */}
      {!isLoadingAQI && error ? (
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
                Hệ thống cần tọa độ của bạn để xác định trạm quan trắc gần nhất và cung cấp chỉ số AQI chính xác.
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
                Hiện tại không có trạm quan trắc không khí nào hoạt động trong bán kính 20 km tính từ vị trí của bạn.
              </p>
            </div>
          ) : error.code === "NO_DATA" ? (
            <div className="space-y-2">
              <h2 className="font-bold text-base text-foreground">
                Trạm đo chưa có dữ liệu
              </h2>
              <p className="text-xs text-muted-foreground max-w-sm mx-auto">
                Trạm quan trắc gần bạn đang trong quá trình bảo trì hoặc chưa có số liệu đo mới. Vui lòng quay lại sau.
              </p>
            </div>
          ) : error.code === "DATA_STALE" ? (
            <div className="space-y-2">
              <h2 className="font-bold text-base text-foreground">
                Dữ liệu đo quá hạn (&gt; 3 giờ)
              </h2>
              <p className="text-xs text-muted-foreground max-w-sm mx-auto">
                Dữ liệu quan trắc gần nhất đã vượt quá 3 giờ so với hiện tại, không đảm bảo độ tin cậy để hiển thị.
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              <h2 className="font-bold text-base text-foreground">
                Không thể tải dữ liệu
              </h2>
              <p className="text-xs text-muted-foreground max-w-sm mx-auto">
                {error.message}
              </p>
              <Button
                size="sm"
                variant="outline"
                onClick={() => void fetchAQI(selectedLocationId)}
              >
                Thử lại
              </Button>
            </div>
          )}
        </Card>
      ) : null}

      {/* Main 12-Col Bento Dashboard */}
      {aqiData ? (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
          {/* Left Column: Gauge Hero + Quick Links */}
          <div className="lg:col-span-5 space-y-4">
            <Card className="border shadow-xs bg-card overflow-hidden">
              <AqiGauge
                aqi={aqiData.reading.aqi}
                level={aqiData.reading.level}
                thresholdAqi={user?.alert_threshold?.threshold_aqi}
              />
            </Card>

            <div className="grid grid-cols-2 gap-3">
              <Link
                href="/history"
                className="flex items-center gap-2.5 p-3.5 rounded-xl border bg-card hover:bg-secondary/40 transition-colors"
              >
                <div className="w-8 h-8 rounded-lg bg-secondary text-primary flex items-center justify-center shrink-0">
                  <LineChart className="w-4 h-4" />
                </div>
                <div className="min-w-0">
                  <span className="text-xs font-semibold text-foreground block truncate">
                    Lịch sử AQI
                  </span>
                  <span className="text-[11px] text-muted-foreground block truncate">
                    Biểu đồ 7 / 30 ngày
                  </span>
                </div>
              </Link>

              <Link
                href="/alerts"
                className="flex items-center gap-2.5 p-3.5 rounded-xl border bg-card hover:bg-secondary/40 transition-colors"
              >
                <div className="w-8 h-8 rounded-lg bg-secondary text-primary flex items-center justify-center shrink-0">
                  <Bell className="w-4 h-4" />
                </div>
                <div className="min-w-0">
                  <span className="text-xs font-semibold text-foreground block truncate">
                    Cảnh báo
                  </span>
                  <span className="text-[11px] text-muted-foreground block truncate">
                    Nhật ký đã gửi
                  </span>
                </div>
              </Link>
            </div>
          </div>

          {/* Right Column: Advice + 6 Pollutants */}
          <div className="lg:col-span-7">
            <AqiCard data={aqiData} />
          </div>
        </div>
      ) : null}
    </div>
  );
}
