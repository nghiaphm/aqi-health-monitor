"use client";

import Link from "next/link";
import { SignUp } from "@clerk/nextjs";
import { Wind } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { isClerkEnabled } from "@/store/auth-store";

export default function RegisterPage() {
  if (isClerkEnabled) {
    return (
      <div className="min-h-screen flex flex-col items-center justify-center p-4 bg-background gap-4">
        <div className="flex items-center gap-2.5">
          <div className="w-9 h-9 rounded-xl bg-primary text-primary-foreground flex items-center justify-center shadow-xs">
            <Wind className="w-4 h-4" />
          </div>
          <span className="text-base font-bold tracking-tight">
            AQI Health Monitor
          </span>
        </div>
        <SignUp
          routing="hash"
          fallbackRedirectUrl="/onboarding"
          signInUrl="/login"
        />
        <Link
          href="/"
          className="text-xs text-muted-foreground hover:text-foreground transition-colors"
        >
          Về trang chủ
        </Link>
      </div>
    );
  }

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
            Xác thực tập trung qua Clerk
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <p className="text-xs text-muted-foreground leading-relaxed">
            Cấu hình biến{" "}
            <code className="font-mono text-foreground">
              NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY
            </code>{" "}
            để kích hoạt đăng ký qua Clerk, hoặc dùng chế độ Dev Token tại trang
            đăng nhập.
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
