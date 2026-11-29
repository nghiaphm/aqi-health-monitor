# Current Task

> File này chỉ chứa checklist của **bước đang làm**. Khi bước này hoàn thành, **xóa sạch nội dung và viết lại cho bước kế tiếp**.
> Bước 8 (Continuous Feature-based Implementation: `S08-FG-01`–`S08-FG-04` + Frontend Redesign) đã hoàn tất và đóng lại; lịch sử chi tiết xem tại `task/CHANGELOG.md`.

## Bước 9 — Integrated Security & Testing (`S09`)

> Nguồn đặc tả: `task/TASKS_V2_CANDIDATE.md` (§7.1).
> Nguyên tắc cốt lõi: **Không viết lại unit test đã có của từng tính năng** — tái sử dụng bằng chứng từ Bước 7 & Bước 8, tập trung kiểm chứng **tương tác liên tính năng (cross-feature)**, **bảo mật/cách ly người dùng**, **tính toàn vẹn DB/Worker khi lỗi**, và **báo cáo hồi quy tổng thể**.
> Milestone alias: `S09-M01` (System Verification Result) → `S09-VG-01`.
> Quy tắc bắt buộc: Phải chốt **Clarification Gate (`S09-CL-01`)** trước khi ký duyệt cuối cùng (`S09-VG-01`), và tách bạch rõ bằng chứng chạy bằng **harness/fixture** với **môi trường live**.

---

### Clarification Gate

- [x] `S09-CL-01` (`APPROVED`, kèm 1 điều kiện tiên quyết): **Verification Scope / Environment Decision** — ma trận kiểm thử đã chốt:
  - **Revision & nhánh**: mọi nhánh con (kể cả nhánh kiểm thử Bước 9, đặt tên theo nội dung như `test/integrated-verification`, không dùng tên bước) phải checkout trực tiếp từ `origin/main` mới nhất; không tách chéo giữa các nhánh con; không chạy trên nhánh tích hợp tạm.
  - **Dịch vụ ngoài (Keycloak/OIDC, WAQI, Resend, Web Push VAPID)**: `harness/fixture` có kiểm soát (JWKS + RS256 giả lập, `httptest`/HTTP transport giả). Báo cáo ghi rõ nguồn `harness`, **không** tuyên bố `live`/production.
  - **Hạ tầng thật cho `S09-T04`**: Docker Compose `aqi-postgres` (PG16 + TimescaleDB + PostGIS) và `aqi-redis` thật; dùng database scratch cô lập, xóa sau khi chạy, không đụng DB chính/volume.
  - **Bảo mật `S09-T03`**: ma trận negative HTTP đa user (không/sai/hết hạn JWT, sai issuer, IDOR trên `locations`/`history`/`alerts`/`push-subscriptions`), validation biên, rà soát secrets bằng quét source + config + log, kiểm tra `NEXT_PUBLIC_*` không lộ secret. Ngoài phạm vi: pentest doanh nghiệp, RBAC/admin mới, dependency vulnerability scan.
  - **Tiêu chí lỗi chặn (`blocking`) cho `S09-VG-01`**: lộ dữ liệu chéo user, bypass auth, mất/trùng dữ liệu vi phạm bất biến DB, cảnh báo sai ngưỡng/cooldown, crash luồng chính. Lỗi UI nhỏ và giới hạn môi trường ghi vào danh sách limitations, không chặn.
  - **Điều kiện tiên quyết đã thông (`UNBLOCKED`)**: PR #20 (`feature/alert-engine` → `main`, commit `b5abc79`) đã được merge vào `origin/main` (`git merge-base --is-ancestor 7bd21cf origin/main` = `0`). Nhánh kiểm thử `test/integrated-verification` đã được tạo trực tiếp từ `origin/main` (`b5abc79`).

---

### Implementation & Verification Tasks

- [x] `S09-T01` (`DONE`): **Verification Inventory & Coverage Review** — đã kiểm kê toàn bộ 47 test Go hiện có + bằng chứng FE/BE từ Bước 7 & Bước 8 trên nhánh `test/integrated-verification` (`b5abc79`), phân loại nguồn `unit/fixture` vs `harness+Docker DB` vs `live browser`, đối chiếu với `API §§2–5` & `BR §§0–4`, và xác định 6 khoảng trống hệ thống cần phủ trong `S09-T02`–`S09-T04`.
- [x] `S09-T02` (`DONE`): **Cross-feature E2E Journeys** — đã kiểm thử xuyên suốt 6 luồng tích hợp trên nhánh `test/integrated-verification` (`b5abc79`):
  - Backend E2E (`TestCrossFeature_E2E_AllJourneys` trên Docker `aqi-postgres` + `aqi-redis` + OIDC/WAQI/Resend/VAPID harness): `GET /me → POST /health-profile → POST /locations → GET /aqi/current` (`115`), `POST /push-subscriptions` + VAPID push, nâng/hạ `custom_threshold_aqi` (`130` không kích hoạt → `90` kích hoạt khi AQI `116`), `FetchReadings → AsynqAlertEnqueuer → CheckAlertsHandler → NotificationService → alerts_log` (`push=1, email=1, alerts=2`), `GET /aqi/history?range=7d` (`history_samples=2`), `GET /api/v1/alerts` (`2` bản ghi `sent`).
  - Live Browser UI (`http://localhost:3000` + Go API `:18000` + Docker DB `aqi_s09_t02_fe`): `/login` (RS256 harness JWT) → `/onboarding` (Hen suyễn + Người trưởng thành + Nhạy cảm hơn + Hà Nội `21.028511, 105.854444`) → `/dashboard` (AQI `168` `Xấu`, `Vượt ngưỡng bảo vệ`, `Ngưỡng 80`, 6 chất ô nhiễm, 3 khuyến nghị) → `/history` (Recharts 3 mốc, Avg `119` / Max `168` / Min `72`, đường ngưỡng `80`) → `/alerts` (thông báo `Đã gửi` & empty state `Chưa có cảnh báo nào`), `0` console errors, `0/50` failed requests.
- [x] `S09-T03` (`DONE`): **Authentication, Authorization & Security Verification** — đã xác minh toàn bộ lớp bảo mật & cách ly dữ liệu trên nhánh `test/integrated-verification`:
  - **JWT Auth Matrix (64 case)** ([security_test.go](file:///d:/Project/aqi-health-monitor/backend/internal/handler/security_test.go)): toàn bộ 8 endpoint bảo vệ trả `401 UNAUTHORIZED` với 8 kịch bản âm tính (thiếu header, `Basic`, `Bearer ` rỗng, JWT sai cấu trúc, chữ ký RSA không tin cậy, JWT hết hạn, sai `iss`, thiếu `sub`).
  - **Input Validation Biên & CORS (17 case)** ([security_test.go](file:///d:/Project/aqi-health-monitor/backend/internal/handler/security_test.go)): xác nhận `custom_threshold_aqi` `49`/`0` → `422 THRESHOLD_TOO_LOW` (không clamp), `-1`/`501` → `400`, tọa độ/label/city biên → `400`, `location_id` dạng SQLi → `400`, push endpoint `http://` → `400`, `limit`/`offset` biên → `400`, origin ngoài whitelist không nhận `Access-Control-Allow-Origin`.
  - **Multi-User Data Isolation trên DB thật** ([security_isolation_integration_test.go](file:///d:/Project/aqi-health-monitor/backend/internal/handler/security_isolation_integration_test.go), Docker `aqi-postgres` scratch DB `aqi_s09_t03_sec`): User B không đọc được `location` của User A qua `/aqi/current` & `/aqi/history` (`404 LOCATION_NOT_FOUND`), `/me` & `/alerts` chỉ trả dữ liệu của User B, và `DELETE /push-subscriptions` với endpoint của User A trả `404 SUBSCRIPTION_NOT_FOUND` (subscription của User A giữ nguyên `is_active = true`).
  - **Secret & Logging Audit + Khắc phục lỗi rò rỉ WAQI token**: không có `.env` thật trong git (chỉ có `.env.example` placeholder), `frontend/` không lộ private secret qua `NEXT_PUBLIC_*` (lưu ý `NEXT_PUBLIC_DEV_TOKEN` chỉ dùng local dev, không đặt trên production). Phát hiện và khắc phục lỗi `*url.Error` trong [client.go](file:///d:/Project/aqi-health-monitor/backend/pkg/waqi/client.go) làm lộ raw `WAQI_API_TOKEN` vào chuỗi lỗi/log khi lỗi transport (đã tái hiện bằng [client_test.go](file:///d:/Project/aqi-health-monitor/backend/pkg/waqi/client_test.go) và xác nhận `PASS` sau khi `sanitizeURLError`).
- [x] `S09-T04` (`DONE`): **Database, Worker & Failure Recovery Verification** — đã xác minh toàn bộ bất biến DB, Worker & Failure Recovery trên Docker PostgreSQL 16 (`timescale/timescaledb-ha:pg16`) + Redis 7 (`redis:7-alpine`) thật:
  - **Migrations round-trip**: toàn bộ 12 cặp migration (`000001`–`000012`) chạy `up → down -all → up` thành công không lỗi trên scratch DB `aqi_s09_t04_mig`.
  - **DB Integrity & Worker Reliability** ([reliability_recovery_integration_test.go](file:///d:/Project/aqi-health-monitor/backend/internal/worker/reliability_recovery_integration_test.go), `TestS09_T04_DBIntegrity_WorkerReliability_And_FailureRecovery`, `2.25s` trên scratch DB `aqi_s09_t04_rel` + `127.0.0.1:6379`):
    - Transaction `health_profiles` + `alert_thresholds` cập nhật đồng bộ 1 dòng/user.
    - 5 goroutine ghi đồng thời `user_locations` cùng `(user_id, 'home')` không lỗi, giữ đúng 1 dòng (`UNIQUE (user_id, label)`).
    - Cô lập lỗi ingestion (`total=3, success=1, skipped=1, failed=1, inserted=1, alert_enqueued=1`) và idempotency lần 2 (`inserted=0, alert_enqueued=0`).
    - Redis distributed lock (`SkippedLock=true`, `0` gửi) và cooldown `6h` `(user_id, station_id)` (`SkippedCooldown=1`).
    - Web Push `410 Gone` gọi đúng 1 lần (không retry) và soft-disable ngay (`is_active=false`, `last_failed_at != NULL`); Email lỗi `500` retry đúng 1 lần → `sent`; partial failure (Push `sent`, Email `failed` sau 2 lần thử) ghi log độc lập chính xác.
- [x] `S09-T05` (`DONE`): **Integrated Regression & Report** — đã hoàn tất hồi quy tổng thể (Backend CI offline + Linux build, 8/8 Real-DB & Redis integration tests, Frontend lint/tsc/build, Live Browser E2E) và lập báo cáo tại [S09-INTEGRATED-VERIFICATION-REPORT.md](file:///d:/Project/aqi-health-monitor/task/audit/S09-INTEGRATED-VERIFICATION-REPORT.md) (`0` lỗi chặn tồn đọng; đã xử lý triệt để lỗi rò rỉ `WAQI_API_TOKEN` `S09-F01` và ghi rõ ranh giới `harness` vs hạ tầng thật).

---

### System-level Verification Gate

- [x] `S09-VG-01` / `S09-M01` (`APPROVED`): **System-level Verification Gate** — đã được chủ dự án phê duyệt sau khi hoàn tất toàn bộ `S09-T01`–`S09-T05` trên nhánh `test/integrated-verification` (`0` lỗi chặn tồn đọng trong phạm vi `S09-CL-01`; báo cáo tại [S09-INTEGRATED-VERIFICATION-REPORT.md](file:///d:/Project/aqi-health-monitor/task/audit/S09-INTEGRATED-VERIFICATION-REPORT.md)). Bước 9 hoàn thành.
