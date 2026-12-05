"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { SignIn } from "@clerk/nextjs";
import { AlertCircle, Wind } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { isClerkEnabled, useAuth } from "@/store/auth-store";

export default function LoginPage() {
  const router = useRouter();
  const { loginWithToken } = useAuth();
  const [tokenInput, setTokenInput] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);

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
        <SignIn
          routing="hash"
          fallbackRedirectUrl="/dashboard"
          signUpUrl="/register"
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

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!tokenInput.trim()) {
      setErrorMsg("Vui lòng nhập Bearer JWT Token.");
      return;
    }

    setIsLoading(true);
    setErrorMsg(null);
    try {
      await loginWithToken(tokenInput.trim());
      router.push("/dashboard");
    } catch (err: unknown) {
      setErrorMsg(
        err instanceof Error
          ? err.message
          : "Đăng nhập thất bại. Vui lòng kiểm tra lại token."
      );
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4 bg-background">
      <Card className="max-w-md w-full border shadow-sm bg-card">
        <CardHeader className="text-center space-y-2 pb-4">
          <div className="w-11 h-11 rounded-2xl bg-primary text-primary-foreground flex items-center justify-center mx-auto shadow-xs">
            <Wind className="w-5 h-5" />
          </div>
          <CardTitle className="text-xl font-bold tracking-tight">
            Đăng nhập AQI Health Monitor
          </CardTitle>
          <CardDescription className="text-xs leading-relaxed">
            Chế độ Dev/Test (chưa cấu hình Clerk): nhập Bearer Token để xác thực
            và đồng bộ hồ sơ sức khỏe của bạn.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            {errorMsg ? (
              <div
                role="alert"
                className="flex items-start gap-2 p-3 text-xs rounded-xl bg-destructive/10 text-destructive border border-destructive/20"
              >
                <AlertCircle className="w-4 h-4 shrink-0 mt-0.5" />
                <span>{errorMsg}</span>
              </div>
            ) : null}

            <div className="space-y-1.5">
              <label
                htmlFor="jwt-token-input"
                className="text-xs font-semibold block"
              >
                JWT Bearer Token
              </label>
              <Input
                id="jwt-token-input"
                value={tokenInput}
                onChange={(e) => setTokenInput(e.target.value)}
                placeholder="eyJhbGciOiJSUzI1NiIs..."
                className="font-mono text-xs h-11"
                autoComplete="off"
              />
            </div>

            <Button
              type="submit"
              className="w-full h-11 text-sm font-semibold"
              disabled={isLoading}
            >
              {isLoading ? "Đang xác thực..." : "Xác nhận & Đăng nhập"}
            </Button>

            <div className="text-center pt-1">
              <Link
                href="/"
                className="text-xs text-muted-foreground hover:text-foreground transition-colors"
              >
                Về trang chủ
              </Link>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
