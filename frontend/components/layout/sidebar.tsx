"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Activity,
  Bell,
  LineChart,
  LogOut,
  MapPin,
  ShieldCheck,
  UserCircle2,
  Wind,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/store/auth-store";

export const APP_NAV_ITEMS = [
  { href: "/dashboard", label: "Tổng quan", shortLabel: "Tổng quan", icon: Activity },
  { href: "/history", label: "Lịch sử AQI", shortLabel: "Lịch sử", icon: LineChart },
  { href: "/alerts", label: "Cảnh báo", shortLabel: "Cảnh báo", icon: Bell },
  { href: "/locations", label: "Vị trí", shortLabel: "Vị trí", icon: MapPin },
  { href: "/profile", label: "Hồ sơ sức khỏe", shortLabel: "Hồ sơ", icon: UserCircle2 },
] as const;

export function Sidebar() {
  const pathname = usePathname();
  const router = useRouter();
  const { user, logout } = useAuth();

  const handleLogout = () => {
    logout();
    router.push("/login");
  };

  return (
    <aside
      aria-label="Điều hướng chính"
      className="hidden lg:flex lg:w-64 lg:flex-col lg:fixed lg:inset-y-0 border-r bg-sidebar text-sidebar-foreground z-30"
    >
      {/* Brand */}
      <div className="h-16 px-5 flex items-center gap-2.5 border-b border-sidebar-border">
        <Link
          href="/dashboard"
          className="flex items-center gap-2.5 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring rounded-lg"
        >
          <div className="w-9 h-9 rounded-xl bg-primary text-primary-foreground flex items-center justify-center shadow-xs shrink-0">
            <Wind className="w-5 h-5" />
          </div>
          <div className="leading-tight">
            <span className="font-bold text-sm tracking-tight block">
              AQI Health
            </span>
            <span className="text-[11px] text-muted-foreground block">
              Giám sát hô hấp
            </span>
          </div>
        </Link>
      </div>

      {/* Primary Links */}
      <nav className="flex-1 px-3 py-4 space-y-1 overflow-y-auto">
        {APP_NAV_ITEMS.map((item) => {
          const Icon = item.icon;
          const isActive =
            pathname === item.href || pathname.startsWith(`${item.href}/`);
          return (
            <Link
              key={item.href}
              href={item.href}
              aria-current={isActive ? "page" : undefined}
              className={`flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition-colors ${
                isActive
                  ? "bg-sidebar-accent text-sidebar-accent-foreground font-semibold"
                  : "text-muted-foreground hover:bg-muted/70 hover:text-foreground"
              }`}
            >
              <Icon className="w-4 h-4 shrink-0" />
              <span>{item.label}</span>
            </Link>
          );
        })}
      </nav>

      {/* Personal Threshold Pill + Account Footer */}
      <div className="p-3 border-t border-sidebar-border space-y-2.5">
        {user?.alert_threshold ? (
          <Link
            href="/profile"
            className="flex items-center justify-between px-3 py-2.5 rounded-xl bg-secondary/70 hover:bg-secondary transition-colors"
          >
            <div className="flex items-center gap-2 min-w-0">
              <ShieldCheck className="w-4 h-4 text-primary shrink-0" />
              <span className="text-xs font-medium text-secondary-foreground truncate">
                Ngưỡng bảo vệ
              </span>
            </div>
            <span className="text-sm font-extrabold text-primary tabular-nums">
              AQI {user.alert_threshold.threshold_aqi}
            </span>
          </Link>
        ) : null}

        <div className="flex items-center justify-between gap-2 px-2 py-1">
          <div className="min-w-0">
            <p className="text-xs font-semibold text-foreground truncate">
              {user?.full_name || "Người dùng"}
            </p>
            <p className="text-[11px] text-muted-foreground truncate">
              {user?.email || ""}
            </p>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            onClick={handleLogout}
            title="Đăng xuất"
            aria-label="Đăng xuất"
            className="text-muted-foreground hover:text-destructive shrink-0"
          >
            <LogOut className="w-4 h-4" />
          </Button>
        </div>
      </div>
    </aside>
  );
}
