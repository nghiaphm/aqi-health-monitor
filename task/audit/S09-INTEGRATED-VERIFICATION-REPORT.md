# Bước 9 — Báo Cáo Kiểm Thử Tích Hợp & Bảo Mật Tổng Thể MVP (`S09-T05`)

- **Ngày lập**: 2026-11-29
- **Nhánh kiểm thử**: `test/integrated-verification` (tách trực tiếp từ `origin/main` tại commit `b5abc79`, bao gồm đủ PR #16–#20: `S08-FG-01`, `S08-FG-03`, `S08-FG-04`, Frontend Redesign, và `S08-FG-02` Alert Engine).
- **Quyết định phạm vi & môi trường (`S09-CL-01`)**: `APPROVED`.

---

## 1. Phân Biệt Nguồn Bằng Chứng & Giới Hạn Môi Trường (Provenance)

Báo cáo này tách bạch rõ thành phần chạy trên hạ tầng thật và thành phần chạy qua `harness/fixture` có kiểm soát — **không suy diễn kết quả harness thành xác minh live/production**:

| Thành phần | Chế độ trong Bước 9 | Ghi chú / Giới hạn |
|---|---|---|
| PostgreSQL 16 + PostGIS + TimescaleDB | **Real Docker** (`aqi-postgres`, `timescale/timescaledb-ha:pg16`, `:5432`) | Chạy trên scratch DB tách biệt (`aqi_s09_*`), áp đủ 12 cặp migration và xóa sạch (`DROP DATABASE`) sau mỗi lần chạy; không đụng DB/volume chính. |
| Redis 7 + Asynq Queue + Distributed Lock | **Real Docker** (`aqi-redis`, `redis:7-alpine`, `:6379`) | Chạy thật Asynq client/server enqueue/dequeue và `RedisAlertLock`. |
| Frontend Next.js 16 + Go HTTP API | **Real local runtime + Real browser** (`http://localhost:3000`, API `:18000`) | Kiểm thử trực tiếp giao diện người dùng (viewport `1440x900`) với `0` console errors và `0/50` failed requests. |
| Keycloak / OIDC JWKS | **Controlled Harness** (RS256 local JWKS HTTP server) | Kiểm thử đúng chữ ký RS256, `exp`, `iss`, `sub`; không kết nối Keycloak production. |
| WAQI API, Resend Email, Web Push VAPID | **Controlled Harness** (in-memory HTTP / `httptest` server) | Giữ nguyên giao thức HTTP, mã hóa VAPID thật (`webpush-go`), payload JSON và status code (`200`/`201`/`410`/`500`); không gửi ra nhà cung cấp live bên ngoài. |
| Go race detector (`-race`) | **Giới hạn môi trường Windows** | Máy Windows không bật 64-bit CGO gcc nên chạy `go test -count=1 ./...`; race detector chạy đầy đủ trên Linux GitHub Actions CI (`backend-ci.yml`). |

---

## 2. Kết Quả Hồi Quy Tổng Thể (`S09-T01` – `S09-T05`)

### 2.1 Backend CI Offline & Cross-Compile (`backend/`)
- `go mod verify` → `all modules verified` (exit `0`). *(Lưu ý: `go mod tidy -diff` trên Windows báo khác biệt CRLF vs LF trên 168 dòng của `go.sum` do cấu hình checkout Windows; không có sai khác nội dung dependency nào.)*
- `go vet ./...` → exit `0`.
- `go test -count=1 ./...` → **PASS** toàn bộ 5 package có test:
  - `aqi-health-monitor/backend/internal/handler` (`0.592s`) — gồm 64 case JWT auth matrix + 16 case input validation biên + CORS (`S09-T03`).
  - `aqi-health-monitor/backend/internal/middleware` (`0.856s`).
  - `aqi-health-monitor/backend/internal/service` (`0.334s`).
  - `aqi-health-monitor/backend/internal/worker` (`0.277s`).
  - `aqi-health-monitor/backend/pkg/waqi` (`1.150s`) — gồm test chống rò rỉ `WAQI_API_TOKEN` (`S09-T03`).
- `CGO_ENABLED=0 GOOS=linux go build ./cmd/api` và `./cmd/worker` → exit `0`.

### 2.2 Backend Real-DB & Real-Redis Integration Regression (8/8 PASS)
Mỗi test chạy trên trạng thái DB sạch (12 migrations `000001`–`000012` trên Docker `aqi-postgres` + Docker `aqi-redis` `127.0.0.1:6379`):

| # | Test Suite | Phạm vi kiểm chứng | Kết quả |
|---|---|---|---|
| 1 | `TestAQIHistory_HTTP_TimescaleIntegration` (`handler`) | `GET /api/v1/aqi/history` (`7d`/`30d` `time_bucket`, empty `200 []`) | **PASS** (`0.20s`) |
| 2 | `TestAlertHistory_HTTP_DBIntegration` (`handler`) | `GET /api/v1/alerts` (pagination, JOIN `stations`/`user_locations`) | **PASS** (`0.07s`) |
| 3 | `TestPushSubscriptionsIntegration_EndToEndDB` (`handler`, `-tags=integration`) | `POST`/`DELETE /api/v1/push-subscriptions` end-to-end DB | **PASS** (`0.13s`) |
| 4 | `TestSecurity_MultiUserIsolation_HTTP` (`handler`, `S09-T03`) | Cách ly User A vs User B trên `/me`, `/aqi/current`, `/aqi/history`, `/alerts`, `DELETE /push-subscriptions` | **PASS** (`0.13s`) |
| 5 | `TestAQIService_GetHistory_TimescaleIntegration` (`service`) | TimescaleDB `time_bucket` 6h/1d aggregation | **PASS** (`0.09s`) |
| 6 | `TestAlertFlow_E2E_IngestionToDelivery` (`worker`) | Ingestion → alert eval → delivery → `alerts_log` + `410` disable | **PASS** (`0.15s`) |
| 7 | `TestCrossFeature_E2E_AllJourneys` (`worker`, `S09-T02`) | 6 luồng liên tính năng qua HTTP API + Docker Postgres + Real Asynq/Redis (`push=1 email=1 alerts=2 history_samples=2`) | **PASS** (`2.92s`) |
| 8 | `TestS09_T04_DBIntegrity_WorkerReliability_And_FailureRecovery` (`worker`, `S09-T04`) | Tx `health_profiles`+`alert_thresholds`, 5-goroutine concurrent `user_locations`, idempotency + fault isolation ingestion, Redis lock, 6h cooldown, 410 soft-disable, 1-retry email, partial failure | **PASS** (`2.27s`) |

### 2.3 SQL Migrations Round-Trip (`S09-T04`)
- `migrate up` (12/12) → `migrate down -all` (12/12) → `migrate up` (12/12) trên scratch DB `aqi_s09_t04_mig` → **PASS** (`MIGRATIONS_ROUNDTRIP_PASS`).

### 2.4 Frontend CI & Live Browser E2E (`frontend/`)
- `npm run lint` (ESLint 9) → **PASS** (0 errors).
- `npx tsc --noEmit` (TypeScript strict) → **PASS** (0 errors).
- `npm run build` (`next build --webpack`, output `standalone`, 12/12 static/dynamic routes) → **PASS**.
- **Live Browser E2E (`S09-T02`)** trên `http://localhost:3000` + Go API `:18000` + Docker DB `aqi_s09_t02_fe`:
  - `/login` (RS256 harness JWT) → tự động chuyển `/onboarding` → Bước 1 (`Hen suyễn`, `Người trưởng thành`, `Nhạy cảm hơn`) + Bước 2 (`Hà Nội` `21.028511, 105.854444`) → `/dashboard` (`AQI 168` `Xấu`, `Vượt ngưỡng bảo vệ`, `Ngưỡng 80`, 6 chất ô nhiễm, 3 khuyến nghị) → `/history` (Recharts 3 mốc, Avg `119` / Max `168` / Min `72`, đường ngưỡng `80`) → `/alerts` (thông báo `Đã gửi` & empty state `Chưa có cảnh báo nào`).
  - Kết quả: **PASS** (`0` console errors, `0/50` failed/CORS requests).

---

## 3. Xử Lý Phát Hiện & Lỗi Chặn (`Blocking Finding Disposition`)

| ID | Mức độ | Mô tả phát hiện | Trạng thái xử lý | Bằng chứng xác minh |
|---|---|---|---|---|
| **S09-F01** | **High (Security / Secret Leak)** | Trong `backend/pkg/waqi/client.go`, khi `http.Client.Do(req)` gặp lỗi transport, `*url.Error` chứa nguyên URL kèm `?token=<WAQI_API_TOKEN>`, sau đó bị `aqi_service.go` ghi qua `slog.Warn`. | **FIXED (Repro-First)** — bổ sung `sanitizeURLError` thay `token=REDACTED` trong `backend/pkg/waqi/client.go`. | `TestClient_TransportErrorDoesNotLeakToken` (`backend/pkg/waqi/client_test.go`): `FAIL` trước sửa → `PASS` sau sửa. |
| **S09-F02** | **Info (Hygiene / Ops)** | `frontend/lib/api/client.ts:39` đọc tuỳ chọn `NEXT_PUBLIC_DEV_TOKEN` cho chế độ dev local (không có trong `.env.example`, không chứa secret mặc định). | **ACCEPTED (Non-blocking)** — ghi nhận giới hạn vận hành: tuyệt đối không đặt `NEXT_PUBLIC_DEV_TOKEN` trong môi trường production. | Kiểm tra `git grep NEXT_PUBLIC_` & `.env.example`. |
| **S09-F03** | **Info (Test Isolation)** | Khi chạy `go test ./...` song song nhiều package cùng lúc vào 1 DB `AQI_TEST_DSN` chung mà không truncate giữa các test, dữ liệu trạm mẫu giữa các package integration ghi đè nhau. | **DOCUMENTED (Non-blocking)** — chạy integration suite theo từng test với DB sạch/truncate (8/8 `PASS`). Không ảnh hưởng unit test offline hay CI mặc định. | 8/8 real-DB integration tests `PASS` với clean DB isolation. |

**Kết luận lỗi chặn**: Hiện tại **0 lỗi chặn còn tồn đọng** (`0 open blocking findings`) trong phạm vi `S09-CL-01`.

---

## 4. Đề Xuất Cổng Nghiệm Thu (`S09-VG-01` / `S09-M01`)

- Toàn bộ `S09-T01` – `S09-T05` đã hoàn thành với đầy đủ bằng chứng thực thi.
- Hệ thống đủ điều kiện đề xuất chủ dự án phê duyệt **`S09-VG-01` / `S09-M01` (System-level Verification Gate)** để đóng Bước 9 và chuẩn bị cho Bước 10 (Dockerization & Deployment).
