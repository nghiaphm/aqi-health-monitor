import { AQILevel } from "./aqi";

export type AlertChannel = "web_push" | "email";
export type AlertStatus = "sent" | "failed";

export interface AlertStationInfo {
  id: string;
  name: string;
  city: string | null;
}

export interface AlertLocationInfo {
  id: string;
  label: string;
  city: string | null;
}

export interface AlertItem {
  id: string;
  aqi: number;
  level: AQILevel;
  channel: AlertChannel;
  status: AlertStatus;
  sent_at: string;
  station: AlertStationInfo;
  location: AlertLocationInfo | null;
}

export interface AlertPagination {
  limit: number;
  offset: number;
  total: number;
  has_more: boolean;
}

export interface AlertListResponse {
  items: AlertItem[];
  pagination: AlertPagination;
}

export interface AlertListParams {
  limit?: number;
  offset?: number;
  channel?: AlertChannel;
  status?: AlertStatus;
}
