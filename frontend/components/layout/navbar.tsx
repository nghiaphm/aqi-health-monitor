"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { LogOut, ShieldCheck, Wind } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/store/auth-store";
import { APP_NAV_ITEMS } from "./sidebar";

export function Navbar() {
  const pathname = usePathname();
  const router = useRouter();
  const { user, logout } = useAuth();

  const handleLogout = () => {
    logout();
    router.push("/login");
  };

  return (
    <>
      {/* Mobile / Tablet Sticky Top Bar */}
      <header className="lg:hidden sticky top-0 z-30 h-14 border-b bg-card/90 backdrop-blur-md px-4 flex items-center justify-between gap-2">
        <Link href="/dashboard" className="flex items-center gap-2">
          <div className="w-8 h-8 rounded-lg bg-primary text-primary-foreground flex items-center justify-center shadow-xs">
            <Wind className="w-4 h-4" />
          </div>
          <span className="font-bold text-sm tracking-tight">AQI Health</span>
        </Link>

        <div className="flex items-center gap-2">
          {user?.alert_threshold ? (
            <Link
              href="/profile"
              className="inline-flex items-center gap-1 rounded-full bg-secondary px-2.5 py-1 text-[11px] font-semibold text-secondary-foreground tabular-nums"
            >
              <ShieldCheck className="w-3.5 h-3.5 text-primary" />
              <span>Ngưỡng {user.alert_threshold.threshold_aqi}</span>
            </Link>
          ) : null}

          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            onClick={handleLogout}
            aria-label="Đăng xuất"
            className="text-muted-foreground hover:text-destructive"
          >
            <LogOut className="w-4 h-4" />
          </Button>
        </div>
      </header>

      {/* Mobile Bottom Tab Bar (>= 44px touch targets) */}
      <nav
        aria-label="Điều hướng di động"
        className="lg:hidden fixed bottom-0 inset-x-0 z-30 border-t bg-card/95 backdrop-blur-md pb-[env(safe-area-inset-bottom)]"
      >
        <div className="grid grid-cols-5">
          {APP_NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const isActive =
              pathname === item.href || pathname.startsWith(`${item.href}/`);
            return (
              <Link
                key={item.href}
                href={item.href}
                aria-current={isActive ? "page" : undefined}
                className={`flex flex-col items-center justify-center gap-0.5 min-h-14 px-1 text-[11px] font-medium transition-colors ${
                  isActive
                    ? "text-primary font-semibold"
                    : "text-muted-foreground hover:text-foreground"
                }`}
              >
                <Icon className="w-4 h-4 shrink-0" />
                <span className="truncate max-w-full">{item.shortLabel}</span>
              </Link>
            );
          })}
        </div>
      </nav>
    </>
  );
}
