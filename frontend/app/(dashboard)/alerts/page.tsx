"use client";

import { useCallback, useEffect, useState } from "react";
import { AlertTriangle, Bell, Info, RefreshCw } from "lucide-react";
import { AlertList } from "@/components/alerts/alert-list";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { getAlerts } from "@/lib/api/alerts";
import { ApiError } from "@/lib/api/client";
import { useAuth } from "@/store/auth-store";
import {
  AlertChannel,
  AlertItem,
  AlertPagination,
  AlertStatus,
} from "@/types/alert";

const PAGE_LIMIT = 20;

export default function AlertsPage() {
  const { user, needsOnboarding } = useAuth();

  const [channelFilter, setChannelFilter] = useState<AlertChannel | "all">("all");
  const [statusFilter, setStatusFilter] = useState<AlertStatus | "all">("all");
  const [items, setItems] = useState<AlertItem[]>([]);
  const [pagination, setPagination] = useState<AlertPagination | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [isLoadingMore, setIsLoadingMore] = useState<boolean>(false);
  const [error, setError] = useState<ApiError | null>(null);

  const toApiError = (err: unknown): ApiError => {
    if (err instanceof ApiError) return err;
    return new ApiError(
      500,
      "INTERNAL_ERROR",
      err instanceof Error ? err.message : "Không thể kết nối đến máy chủ."
    );
  };

  const fetchFirstPage = useCallback(
    async (ch: AlertChannel | "all", st: AlertStatus | "all") => {
      setIsLoading(true);
      setError(null);
      try {
        const data = await getAlerts({
          limit: PAGE_LIMIT,
          offset: 0,
          channel: ch === "all" ? undefined : ch,
          status: st === "all" ? undefined : st,
        });
        setItems(data.items);
        setPagination(data.pagination);
      } catch (err: unknown) {
        setItems([]);
        setPagination(null);
        setError(toApiError(err));
      } finally {
        setIsLoading(false);
      }
    },
    []
  );

  useEffect(() => {
    let cancelled = false;

    if (user && !needsOnboarding) {
      async function load() {
        try {
          const data = await getAlerts({
            limit: PAGE_LIMIT,
            offset: 0,
            channel: channelFilter === "all" ? undefined : channelFilter,
            status: statusFilter === "all" ? undefined : statusFilter,
          });
          if (!cancelled) {
            setItems(data.items);
            setPagination(data.pagination);
            setError(null);
            setIsLoading(false);
          }
        } catch (err: unknown) {
          if (!cancelled) {
            setItems([]);
            setPagination(null);
            setError(toApiError(err));
            setIsLoading(false);
          }
        }
      }

      void load();
    }

    return () => {
      cancelled = true;
    };
  }, [user, needsOnboarding, channelFilter, statusFilter]);

  const handleLoadMore = async () => {
    if (!pagination?.has_more || isLoadingMore) return;
    setIsLoadingMore(true);
    try {
      const data = await getAlerts({
        limit: PAGE_LIMIT,
        offset: items.length,
        channel: channelFilter === "all" ? undefined : channelFilter,
        status: statusFilter === "all" ? undefined : statusFilter,
      });
      setItems((prev) => [...prev, ...data.items]);
      setPagination(data.pagination);
    } catch (err: unknown) {
      setError(toApiError(err));
    } finally {
      setIsLoadingMore(false);
    }
  };

  const hasActiveFilters = channelFilter !== "all" || statusFilter !== "all";

  return (
    <div className="space-y-6">
      {/* Page Header */}
      <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-3">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold tracking-tight text-foreground">
            Lịch sử cảnh báo
          </h1>
          <p className="text-xs text-muted-foreground">
            Xem lại các lần hệ thống gửi cảnh báo khi AQI vượt ngưỡng bảo vệ của bạn.
          </p>
        </div>

        <Button
          variant="outline"
          size="sm"
          onClick={() => void fetchFirstPage(channelFilter, statusFilter)}
          disabled={isLoading}
          className="h-9 gap-1.5 bg-card self-start sm:self-auto"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${isLoading ? "animate-spin" : ""}`} />
          <span>Làm mới</span>
        </Button>
      </div>

      {/* Honest Delivery Semantics Notice */}
      <div className="flex items-start gap-2.5 rounded-xl border bg-card px-4 py-3 text-xs text-muted-foreground">
        <Info className="w-4 h-4 text-primary mt-0.5 shrink-0" />
        <span className="leading-relaxed">
          Trạng thái <strong className="text-foreground">Đã gửi</strong> phản ánh nhà cung cấp thông báo
          (Web Push / Email) đã tiếp nhận yêu cầu từ hệ thống, không đồng nghĩa bằng chứng thiết bị đã hiển
          thị hoặc người dùng đã đọc.
        </span>
      </div>

      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <div
            role="group"
            aria-label="Lọc theo kênh gửi"
            className="inline-flex items-center gap-1 bg-muted p-1 rounded-xl text-xs"
          >
            {(
              [
                { value: "all", label: "Tất cả kênh" },
                { value: "web_push", label: "Web Push" },
                { value: "email", label: "Email" },
              ] as const
            ).map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => {
                  setIsLoading(true);
                  setChannelFilter(opt.value);
                }}
                aria-pressed={channelFilter === opt.value}
                className={`px-3 py-1.5 rounded-lg font-medium transition-colors ${
                  channelFilter === opt.value
                    ? "bg-card text-foreground shadow-xs font-semibold"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>

          <div
            role="group"
            aria-label="Lọc theo trạng thái"
            className="inline-flex items-center gap-1 bg-muted p-1 rounded-xl text-xs"
          >
            {(
              [
                { value: "all", label: "Tất cả trạng thái" },
                { value: "sent", label: "Đã gửi" },
                { value: "failed", label: "Gửi thất bại" },
              ] as const
            ).map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => {
                  setIsLoading(true);
                  setStatusFilter(opt.value);
                }}
                aria-pressed={statusFilter === opt.value}
                className={`px-3 py-1.5 rounded-lg font-medium transition-colors ${
                  statusFilter === opt.value
                    ? "bg-card text-foreground shadow-xs font-semibold"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        {pagination && !error ? (
          <span className="text-xs text-muted-foreground tabular-nums">
            Tổng cộng <strong className="text-foreground">{pagination.total}</strong> bản ghi
          </span>
        ) : null}
      </div>

      {/* Loading State */}
      {isLoading ? (
        <Card className="p-12 text-center border shadow-xs space-y-4">
          <div className="w-12 h-12 rounded-2xl bg-secondary text-primary flex items-center justify-center mx-auto">
            <RefreshCw className="w-5 h-5 animate-spin" />
          </div>
          <p className="text-sm font-medium text-muted-foreground">
            Đang tải lịch sử cảnh báo...
          </p>
        </Card>
      ) : null}

      {/* Error State */}
      {!isLoading && error ? (
        <Card className="border shadow-xs p-8 text-center space-y-3">
          <div className="w-12 h-12 rounded-2xl bg-destructive/10 text-destructive flex items-center justify-center mx-auto">
            <AlertTriangle className="w-6 h-6" />
          </div>
          <h2 className="font-bold text-base text-foreground">
            Không thể tải lịch sử cảnh báo
          </h2>
          <p className="text-xs text-muted-foreground max-w-sm mx-auto">
            {error.message}
          </p>
          <div>
            <Button
              size="sm"
              variant="outline"
              onClick={() => void fetchFirstPage(channelFilter, statusFilter)}
            >
              Thử lại
            </Button>
          </div>
        </Card>
      ) : null}

      {/* Empty State */}
      {!isLoading && !error && items.length === 0 ? (
        <Card className="p-12 text-center border shadow-xs space-y-3">
          <div className="w-12 h-12 rounded-2xl bg-muted flex items-center justify-center mx-auto text-muted-foreground">
            <Bell className="w-6 h-6" />
          </div>
          <h2 className="font-semibold text-sm text-foreground">
            {hasActiveFilters
              ? "Không có cảnh báo nào khớp bộ lọc"
              : "Chưa có cảnh báo nào"}
          </h2>
          <p className="text-xs text-muted-foreground max-w-sm mx-auto leading-relaxed">
            {hasActiveFilters
              ? "Thử thay đổi hoặc xóa bộ lọc kênh và trạng thái để xem toàn bộ lịch sử cảnh báo."
              : "Hệ thống sẽ ghi nhận và hiển thị tại đây mỗi khi chỉ số AQI vượt ngưỡng bảo vệ của bạn."}
          </p>
          {hasActiveFilters ? (
            <div className="pt-1">
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  setIsLoading(true);
                  setChannelFilter("all");
                  setStatusFilter("all");
                }}
              >
                Xóa bộ lọc
              </Button>
            </div>
          ) : null}
        </Card>
      ) : null}

      {/* Populated List + Load More */}
      {!isLoading && !error && items.length > 0 ? (
        <div className="space-y-4">
          <AlertList items={items} />

          {pagination?.has_more ? (
            <div className="flex justify-center pt-1">
              <Button
                variant="outline"
                size="sm"
                onClick={() => void handleLoadMore()}
                disabled={isLoadingMore}
                className="h-9 gap-1.5 bg-card"
              >
                {isLoadingMore ? (
                  <RefreshCw className="w-3.5 h-3.5 animate-spin" />
                ) : null}
                {isLoadingMore ? "Đang tải thêm..." : "Tải thêm cảnh báo"}
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
