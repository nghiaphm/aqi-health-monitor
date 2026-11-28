"use client";

import { useEffect } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Wind } from "lucide-react";
import { Navbar } from "@/components/layout/navbar";
import { Sidebar } from "@/components/layout/sidebar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { useAuth } from "@/store/auth-store";

export default function DashboardLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const router = useRouter();
  const { user, isLoading, needsOnboarding } = useAuth();

  useEffect(() => {
    if (!isLoading && needsOnboarding) {
      router.push("/onboarding");
    }
  }, [isLoading, needsOnboarding, router]);

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background">
        <div className="flex flex-col items-center gap-3">
          <div className="w-11 h-11 rounded-2xl bg-primary/10 text-primary flex items-center justify-center">
            <Wind className="w-5 h-5 animate-spin" />
          </div>
          <span className="text-sm font-medium text-muted-foreground">
            Đang tải hồ sơ sức khỏe...
          </span>
        </div>
      </div>
    );
  }

  if (!user) {
    return (
      <div className="min-h-screen flex items-center justify-center p-4 bg-background">
        <Card className="max-w-md w-full text-center p-8 space-y-5 border shadow-xs">
          <div className="w-12 h-12 rounded-2xl bg-primary text-primary-foreground flex items-center justify-center mx-auto shadow-xs">
            <Wind className="w-6 h-6" />
          </div>
          <div className="space-y-1.5">
            <h1 className="text-xl font-bold tracking-tight">
              Đăng nhập để tiếp tục
            </h1>
            <p className="text-sm text-muted-foreground leading-relaxed">
              Vui lòng đăng nhập tài khoản để xem chỉ số AQI, lịch sử không khí và cảnh báo sức khỏe cá nhân hóa.
            </p>
          </div>
          <div className="pt-1 flex flex-col gap-2">
            <Link href="/login">
              <Button className="w-full h-11">Đăng nhập tài khoản</Button>
            </Link>
            <Link href="/">
              <Button variant="ghost" className="w-full h-10 text-muted-foreground">
                Quay lại trang chủ
              </Button>
            </Link>
          </div>
        </Card>
      </div>
    );
  }

  return (
    <div className="min-h-screen flex flex-col lg:flex-row bg-background">
      <Sidebar />
      <div className="flex-1 flex flex-col lg:pl-64 min-w-0">
        <Navbar />
        <main
          id="main-content"
          className="flex-1 w-full max-w-5xl mx-auto px-4 sm:px-6 lg:px-8 py-6 pb-24 lg:pb-10"
        >
          {children}
        </main>
      </div>
    </div>
  );
}
