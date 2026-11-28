"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  Activity,
  Bell,
  KeyRound,
  MapPin,
  ShieldCheck,
  Wind,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { AQI_LEVELS } from "@/lib/constants";
import { useAuth } from "@/store/auth-store";
import { AQILevel } from "@/types/aqi";

const PREVIEW_LEVELS: AQILevel[] = [
  "good",
  "moderate",
  "unhealthy_sensitive",
  "unhealthy",
  "very_unhealthy",
  "hazardous",
];

export default function Home() {
  const router = useRouter();
  const { user, loginWithToken, logout } = useAuth();
  const [inputToken, setInputToken] = useState("");
  const [showDevTokenInput, setShowDevTokenInput] = useState(false);

  const handleApplyToken = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!inputToken.trim()) return;
    await loginWithToken(inputToken.trim());
    router.push("/dashboard");
  };

  return (
    <div className="min-h-screen flex flex-col bg-background text-foreground">
      {/* Top Header */}
      <header className="sticky top-0 z-20 border-b bg-card/90 backdrop-blur-md">
        <div className="max-w-6xl mx-auto px-4 sm:px-6 h-16 flex items-center justify-between gap-3">
          <Link href="/" className="flex items-center gap-2.5">
            <div className="w-9 h-9 rounded-xl bg-primary text-primary-foreground flex items-center justify-center shadow-xs shrink-0">
              <Wind className="w-5 h-5" />
            </div>
            <span className="font-bold text-base sm:text-lg tracking-tight">
              AQI Health Monitor
            </span>
          </Link>

          <div className="flex items-center gap-2 sm:gap-3">
            {user ? (
              <>
                <span className="text-xs text-muted-foreground hidden md:inline">
                  {user.email || user.full_name}
                </span>
                <Link href="/dashboard">
                  <Button size="sm" className="h-9 px-4">
                    Mở Dashboard
                  </Button>
                </Link>
                <Button size="sm" variant="outline" className="h-9" onClick={logout}>
                  Đăng xuất
                </Button>
              </>
            ) : (
              <>
                <button
                  type="button"
                  onClick={() => setShowDevTokenInput((prev) => !prev)}
                  className="inline-flex items-center gap-1.5 px-3 h-9 rounded-lg text-xs font-medium text-muted-foreground hover:text-foreground hover:bg-muted transition-colors"
                >
                  <KeyRound className="w-3.5 h-3.5" />
                  <span>Dev Token</span>
                </button>
                <Link href="/login">
                  <Button size="sm" className="h-9 px-4">
                    Đăng nhập
                  </Button>
                </Link>
              </>
            )}
          </div>
        </div>
      </header>

      <main id="main-content" className="flex-1">
        {/* Split Product Hero */}
        <section className="max-w-6xl mx-auto px-4 sm:px-6 py-12 sm:py-16 lg:py-20">
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-10 lg:gap-12 items-center">
            <div className="lg:col-span-7 space-y-6">
              <h1 className="text-3xl sm:text-4xl lg:text-5xl font-extrabold tracking-tight leading-[1.12] text-foreground">
                Cảnh báo chất lượng không khí theo hồ sơ hô hấp của bạn
              </h1>

              <p className="text-base sm:text-lg text-muted-foreground leading-relaxed max-w-xl">
                Tự động tính ngưỡng cảnh báo AQI từ 18 tổ hợp bệnh lý và độ tuổi,
                đối chiếu dữ liệu thời gian thực từ trạm quan trắc trong bán kính 20 km
                tại Hà Nội và TP. Hồ Chí Minh.
              </p>

              <div className="flex flex-col sm:flex-row items-stretch sm:items-center gap-3 pt-2">
                <Link href="/dashboard">
                  <Button size="lg" className="w-full sm:w-auto h-11 px-6 text-sm font-semibold">
                    Mở Dashboard AQI
                  </Button>
                </Link>
                <Link href="/onboarding">
                  <Button
                    size="lg"
                    variant="outline"
                    className="w-full sm:w-auto h-11 px-6 text-sm font-semibold bg-card"
                  >
                    Thiết lập hồ sơ sức khỏe
                  </Button>
                </Link>
              </div>

              {showDevTokenInput ? (
                <Card className="max-w-md border shadow-xs bg-card mt-4">
                  <CardHeader className="pb-2">
                    <CardTitle className="text-sm font-semibold flex items-center gap-2">
                      <KeyRound className="w-4 h-4 text-primary" />
                      Đăng nhập nhanh bằng JWT Token (Dev)
                    </CardTitle>
                  </CardHeader>
                  <CardContent>
                    <form onSubmit={handleApplyToken} className="space-y-3">
                      <label htmlFor="home-dev-token" className="sr-only">
                        JWT Bearer Token
                      </label>
                      <Input
                        id="home-dev-token"
                        value={inputToken}
                        onChange={(e) => setInputToken(e.target.value)}
                        placeholder="Dán chuỗi Bearer JWT..."
                        className="text-xs h-10 font-mono"
                      />
                      <Button type="submit" size="sm" className="w-full h-9 text-xs">
                        Áp dụng và mở Dashboard
                      </Button>
                    </form>
                  </CardContent>
                </Card>
              ) : null}
            </div>

            {/* Authentic Product UI Preview: EPA 6-Level Scale */}
            <div className="lg:col-span-5">
              <Card className="border shadow-sm bg-card overflow-hidden">
                <div className="px-5 py-4 border-b bg-secondary/40 flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Activity className="w-4 h-4 text-primary" />
                    <span className="text-sm font-semibold text-foreground">
                      Thang đo AQI chuẩn EPA
                    </span>
                  </div>
                  <span className="text-xs text-muted-foreground tabular-nums">
                    0 – 500
                  </span>
                </div>
                <CardContent className="p-5 space-y-2.5">
                  {PREVIEW_LEVELS.map((lvl) => {
                    const meta = AQI_LEVELS[lvl];
                    return (
                      <div
                        key={lvl}
                        className="flex items-center justify-between gap-3 px-3 py-2 rounded-lg border bg-background/60"
                      >
                        <div className="flex items-center gap-2.5 min-w-0">
                          <span
                            className="w-3 h-3 rounded-full shrink-0"
                            style={{ backgroundColor: meta.colorHex }}
                            aria-hidden="true"
                          />
                          <span className="text-xs font-semibold text-foreground truncate">
                            {meta.label}
                          </span>
                        </div>
                        <span className="text-xs font-mono text-muted-foreground tabular-nums shrink-0">
                          {meta.min}–{meta.max}
                        </span>
                      </div>
                    );
                  })}
                  <p className="text-xs text-muted-foreground pt-2 leading-relaxed">
                    Nhóm hen suyễn, trẻ em hoặc người nhạy cảm được hạ ngưỡng cảnh báo
                    sớm hơn mức chung để chủ động bảo vệ đường thở.
                  </p>
                </CardContent>
              </Card>
            </div>
          </div>
        </section>

        {/* Core Capabilities */}
        <section className="border-t bg-card">
          <div className="max-w-6xl mx-auto px-4 sm:px-6 py-12 sm:py-16">
            <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
              <div className="p-6 rounded-xl border bg-background/60 space-y-2.5">
                <div className="w-10 h-10 rounded-xl bg-secondary text-primary flex items-center justify-center">
                  <ShieldCheck className="w-5 h-5" />
                </div>
                <h2 className="font-semibold text-base text-foreground">
                  Ngưỡng bảo vệ cá nhân hóa
                </h2>
                <p className="text-sm text-muted-foreground leading-relaxed">
                  Tính ngưỡng tự động theo bệnh lý hô hấp, độ tuổi và mức độ nhạy cảm,
                  cho phép tùy chỉnh an toàn trong khoảng 50–500.
                </p>
              </div>

              <div className="p-6 rounded-xl border bg-background/60 space-y-2.5">
                <div className="w-10 h-10 rounded-xl bg-secondary text-primary flex items-center justify-center">
                  <MapPin className="w-5 h-5" />
                </div>
                <h2 className="font-semibold text-base text-foreground">
                  Trạm quan trắc gần nhất
                </h2>
                <p className="text-sm text-muted-foreground leading-relaxed">
                  Truy vấn không gian PostGIS tự động chọn trạm hoạt động trong bán kính
                  20 km cho cả vị trí hiện tại và nhà riêng.
                </p>
              </div>

              <div className="p-6 rounded-xl border bg-background/60 space-y-2.5">
                <div className="w-10 h-10 rounded-xl bg-secondary text-primary flex items-center justify-center">
                  <Bell className="w-5 h-5" />
                </div>
                <h2 className="font-semibold text-base text-foreground">
                  Cảnh báo đa kênh & lịch sử
                </h2>
                <p className="text-sm text-muted-foreground leading-relaxed">
                  Theo dõi xu hướng 7 ngày / 30 ngày bằng TimescaleDB và nhận cảnh báo
                  qua Web Push hoặc Email kèm nhật ký minh bạch.
                </p>
              </div>
            </div>
          </div>
        </section>
      </main>

      <footer className="border-t bg-card py-6">
        <div className="max-w-6xl mx-auto px-4 sm:px-6 flex flex-col sm:flex-row items-center justify-between gap-2 text-xs text-muted-foreground">
          <span>AQI Health Monitor</span>
          <span>Giám sát chất lượng không khí & bảo vệ sức khỏe hô hấp</span>
        </div>
      </footer>
    </div>
  );
}
