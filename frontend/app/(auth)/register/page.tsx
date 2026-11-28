"use client";

import Link from "next/link";
import { Wind } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

export default function RegisterPage() {
  return (
    <div className="min-h-screen flex items-center justify-center p-4 bg-background">
      <Card className="max-w-md w-full border shadow-sm bg-card text-center">
        <CardHeader className="space-y-2 pb-4">
          <div className="w-11 h-11 rounded-2xl bg-primary text-primary-foreground flex items-center justify-center mx-auto shadow-xs">
            <Wind className="w-5 h-5" />
          </div>
          <CardTitle className="text-xl font-bold tracking-tight">
            Đăng ký tài khoản
          </CardTitle>
          <CardDescription className="text-xs">
            Xác thực tập trung qua Keycloak OIDC
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-xs text-muted-foreground leading-relaxed">
            Hệ thống tự động khởi tạo và đồng bộ hồ sơ ngay khi bạn đăng nhập lần đầu tiên qua Keycloak OIDC.
          </p>
          <Link href="/login">
            <Button className="w-full h-11 text-sm font-semibold">
              Đi tới trang đăng nhập
            </Button>
          </Link>
          <div>
            <Link
              href="/"
              className="text-xs text-muted-foreground hover:text-foreground transition-colors"
            >
              Về trang chủ
            </Link>
          </div>
        </CardContent>
      </Card>
    </div>
  );
}
