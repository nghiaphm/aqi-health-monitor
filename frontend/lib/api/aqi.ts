import { apiClient } from "./client";
import { CurrentAQIResponse, HistoryAQIResponse, HistoryRange } from "@/types/aqi";

export async function getCurrentAQI(
  locationId?: string
): Promise<CurrentAQIResponse> {
  const query = locationId ? `?location_id=${encodeURIComponent(locationId)}` : "";
  return apiClient<CurrentAQIResponse>(`/aqi/current${query}`, {
    method: "GET",
  });
}

export async function getAQIHistory(params?: {
  range?: HistoryRange;
  locationId?: string;
}): Promise<HistoryAQIResponse> {
  const search = new URLSearchParams();
  if (params?.range) {
    search.set("range", params.range);
  }
  if (params?.locationId) {
    search.set("location_id", params.locationId);
  }
  const qs = search.toString();
  return apiClient<HistoryAQIResponse>(`/aqi/history${qs ? `?${qs}` : ""}`, {
    method: "GET",
  });
}
