"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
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
import { useAuth } from "@/store/auth-store";

export default function LoginPage() {
  const router = useRouter();
  const { loginWithToken } = useAuth();
  const [tokenInput, setTokenInput] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);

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
            Nhập Bearer Token để xác thực và đồng bộ hồ sơ sức khỏe của bạn.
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
              <label htmlFor="jwt-token-input" className="text-xs font-semibold block">
                JWT Bearer Token
              </label>
              <Input
                id="jwt-token-input"
                value={tokenInput}
                onChange={(e) => setTokenInput(e.target.value)}
                placeholder="eyJhbGciOiJSUzI1NiIs..."
                autoComplete="off"
                className="text-xs h-10 font-mono"
              />
              <p className="text-[11px] text-muted-foreground leading-relaxed">
                Sử dụng access token hợp lệ được cấp từ Keycloak hoặc môi trường kiểm thử OIDC.
              </p>
            </div>

            <Button type="submit" disabled={isLoading} className="w-full h-11 text-sm font-semibold">
              {isLoading ? "Đang xác thực..." : "Xác nhận & Đăng nhập"}
            </Button>

            <div className="flex items-center justify-between pt-2 text-xs text-muted-foreground">
              <Link href="/" className="hover:text-foreground transition-colors">
                Về trang chủ
              </Link>
              <Link href="/register" className="hover:text-foreground transition-colors">
                Chưa có tài khoản?
              </Link>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  );
}
