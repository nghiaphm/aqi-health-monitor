"use client";

import { Home, MapPin } from "lucide-react";
import { LocationPicker } from "@/components/locations/location-picker";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { useAuth } from "@/store/auth-store";

export default function LocationsPage() {
  const { user, refreshUser } = useAuth();
  const locations = user?.locations || [];

  return (
    <div className="space-y-6">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold tracking-tight text-foreground">
          Vị trí quan trắc
        </h1>
        <p className="text-xs text-muted-foreground">
          Quản lý vị trí hiện tại và nhà riêng để tìm trạm đo không khí gần nhất trong bán kính 20 km.
        </p>
      </div>

      {/* Existing Saved Locations */}
      {locations.length > 0 ? (
        <section className="space-y-3">
          <h2 className="text-sm font-semibold text-foreground">
            Vị trí đã lưu
          </h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            {locations.map((loc) => (
              <Card
                key={loc.id}
                className="p-4 border shadow-xs bg-card flex items-start gap-3.5"
              >
                <div className="w-10 h-10 rounded-xl bg-secondary text-primary flex items-center justify-center shrink-0">
                  {loc.label === "home" ? (
                    <Home className="w-5 h-5" />
                  ) : (
                    <MapPin className="w-5 h-5" />
                  )}
                </div>
                <div className="space-y-0.5 min-w-0">
                  <span className="font-semibold text-sm text-foreground block">
                    {loc.label === "home" ? "Nhà riêng" : "Vị trí hiện tại"}
                  </span>
                  <p className="text-xs text-muted-foreground truncate">
                    {loc.city || "Chưa rõ thành phố"}
                  </p>
                  <p className="text-[11px] font-mono text-muted-foreground tabular-nums">
                    {loc.latitude.toFixed(4)}, {loc.longitude.toFixed(4)}
                  </p>
                </div>
              </Card>
            ))}
          </div>
        </section>
      ) : null}

      {/* Add / Update Location */}
      <Card className="border shadow-xs bg-card">
        <CardHeader className="pb-4 border-b">
          <CardTitle className="text-base font-semibold">
            Cập nhật vị trí mới
          </CardTitle>
          <CardDescription className="text-xs">
            Dùng định vị GPS của thiết bị hoặc nhập tọa độ thủ công cho vị trí hiện tại hoặc nhà riêng.
          </CardDescription>
        </CardHeader>
        <CardContent className="pt-6">
          <LocationPicker
            onSuccess={() => {
              void refreshUser();
            }}
          />
        </CardContent>
      </Card>
    </div>
  );
}
