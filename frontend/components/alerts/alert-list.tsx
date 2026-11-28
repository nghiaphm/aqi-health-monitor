"use client";

import { format, formatDistanceToNow } from "date-fns";
import { vi } from "date-fns/locale";
import {
  Bell,
  CheckCircle2,
  Home,
  Mail,
  MapPin,
  XCircle,
} from "lucide-react";
import { AqiBadge } from "@/components/aqi/aqi-badge";
import { Card } from "@/components/ui/card";
import { AlertItem } from "@/types/alert";

interface AlertListProps {
  items: AlertItem[];
}

export function AlertList({ items }: AlertListProps) {
  return (
    <Card className="divide-y border shadow-xs overflow-hidden">
      {items.map((item) => {
        const sentDate = new Date(item.sent_at);
        const relativeTime = formatDistanceToNow(sentDate, {
          addSuffix: true,
          locale: vi,
        });
        const exactTime = format(sentDate, "dd/MM/yyyy HH:mm");
        const isSent = item.status === "sent";
        const isWebPush = item.channel === "web_push";

        return (
          <div
            key={item.id}
            className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 p-4 hover:bg-muted/30 transition-colors"
          >
            <div className="flex items-start gap-3 min-w-0">
              {/* Icon trạng thái */}
              <div
                className={`mt-0.5 w-9 h-9 rounded-full flex items-center justify-center shrink-0 ${
                  isSent
                    ? "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                    : "bg-destructive/10 text-destructive"
                }`}
                title={
                  isSent
                    ? "Hệ thống đã gửi thành công tới nhà cung cấp thông báo"
                    : "Nỗ lực gửi cảnh báo thất bại"
                }
              >
                {isSent ? (
                  <CheckCircle2 className="w-4 h-4" />
                ) : (
                  <XCircle className="w-4 h-4" />
                )}
              </div>

              {/* 2 dòng nội dung: mức AQI + trạm kích hoạt */}
              <div className="space-y-1.5 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <AqiBadge aqi={item.aqi} level={item.level} />

                  <span
                    className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                      isSent
                        ? "bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                        : "bg-destructive/10 text-destructive"
                    }`}
                  >
                    {isSent ? "Đã gửi" : "Gửi thất bại"}
                  </span>

                  <span className="inline-flex items-center gap-1 rounded-full bg-muted px-2 py-0.5 text-[11px] font-medium text-muted-foreground">
                    {isWebPush ? (
                      <Bell className="w-3 h-3" />
                    ) : (
                      <Mail className="w-3 h-3" />
                    )}
                    {isWebPush ? "Web Push" : "Email"}
                  </span>
                </div>

                <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                  <span className="font-medium text-foreground truncate">
                    {item.station.name}
                  </span>
                  {item.station.city && <span>· {item.station.city}</span>}
                  {item.location && (
                    <span className="inline-flex items-center gap-1 text-[11px] bg-muted/60 px-1.5 py-0.5 rounded">
                      {item.location.label === "home" ? (
                        <Home className="w-3 h-3" />
                      ) : (
                        <MapPin className="w-3 h-3" />
                      )}
                      {item.location.label === "home" ? "Nhà riêng" : "Hiện tại"}
                    </span>
                  )}
                </div>
              </div>
            </div>

            {/* Mốc thời gian tương đối + chính xác */}
            <div className="sm:text-right pl-12 sm:pl-0 shrink-0">
              <p className="text-xs font-medium text-foreground">{relativeTime}</p>
              <p className="text-[11px] text-muted-foreground">{exactTime}</p>
            </div>
          </div>
        );
      })}
    </Card>
  );
}
