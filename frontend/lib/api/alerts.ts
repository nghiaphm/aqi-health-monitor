import { apiClient } from "./client";
import { AlertListParams, AlertListResponse } from "@/types/alert";

export async function getAlerts(
  params?: AlertListParams
): Promise<AlertListResponse> {
  const search = new URLSearchParams();
  if (params?.limit !== undefined) {
    search.set("limit", String(params.limit));
  }
  if (params?.offset !== undefined) {
    search.set("offset", String(params.offset));
  }
  if (params?.channel) {
    search.set("channel", params.channel);
  }
  if (params?.status) {
    search.set("status", params.status);
  }
  const qs = search.toString();
  return apiClient<AlertListResponse>(`/alerts${qs ? `?${qs}` : ""}`, {
    method: "GET",
  });
}
