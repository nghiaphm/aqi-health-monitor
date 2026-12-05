# Current Task

> File này chỉ chứa checklist của **bước đang làm**. Khi bước này hoàn thành, **xóa sạch nội dung và viết lại cho bước kế tiếp**.
> Bước 9 (Integrated Security & Testing: `S09-CL-01`, `S09-T01`–`S09-T05`, `S09-VG-01` `APPROVED`) đã hoàn tất và được chủ dự án đóng lại; lịch sử chi tiết xem `task/CHANGELOG.md` và `task/audit/S09-INTEGRATED-VERIFICATION-REPORT.md`.

## Bước 10 — CI/CD & Deployment (`S10`)

> Nguồn đặc tả: `task/TASKS_V2_CANDIDATE.md` (§7.2) + Quyết định kiến trúc & hạ tầng của chủ dự án (2026-12-05).
> Trạng thái: **`PENDING_APPROVAL`** — `S10-CL-01` & `S10-CL-02` đã chốt; chờ chủ dự án duyệt checklist `S10-T01`–`S10-T04` trước khi tạo nhánh thực thi và sửa mã nguồn.
> Milestone alias: `S10-M01` (Deployment Readiness) → `S10-RG-01`.

---

### Kết quả Rà soát Hiện trạng (Audit Keycloak, Auth & Docker)

1. **`docker-compose.yml`**:
   - Đang chứa `keycloak-db` (`postgres:16`), `keycloak` (`quay.io/keycloak/keycloak:26.0`, `:8080`) và volume `keycloak_db_data` → **gỡ bỏ hoàn toàn** (tiết kiệm ~1GB RAM).
   - `backend-api` và `backend-worker` đang bị comment out, còn trỏ `KEYCLOAK_ISSUER` và `depends_on: keycloak`, thiếu các biến môi trường thực tế (`DB_USER`, `DB_PASSWORD`, `DB_NAME`, `CLERK_JWKS_URL`, `CLERK_ISSUER`, `CORS_ALLOWED_ORIGIN`, `VAPID_*`, `RESEND_FROM_EMAIL`).
   - `frontend/next.config.ts` đã bật sẵn `output: 'standalone'`.
2. **Backend Go (`backend/`)**:
   - `internal/auth/jwks_client.go`: hardcode suffix Keycloak `issuer + "/protocol/openid-connect/certs"` → cần refactor `NewJWKSClient(jwksURL string)` nhận trực tiếp `CLERK_JWKS_URL` (`https://<clerk-domain>/.well-known/jwks.json`).
   - `internal/auth/token_verifier.go`: đã dùng RS256 + `lestrrat-go/jwx/v2` + kiểm tra chữ ký/JWKS, `exp`, `iss`, `sub` → tương thích trực tiếp với Clerk JWT.
   - `internal/config/config.go` & `cmd/api/main.go`: thay `KEYCLOAK_ISSUER` bằng `CLERK_JWKS_URL` và `CLERK_ISSUER` (hỗ trợ cấu hình linh hoạt cho cả Clerk thật và OIDC harness trong test).
   - **Lưu ý DB & Email Alert**: bảng `users` (`000002_create_users.up.sql`) có `keycloak_id VARCHAR(255) NOT NULL UNIQUE` (lưu `claims.Sub`, với Clerk là `user_...`) và `email VARCHAR(255) NOT NULL` (cần cho Resend email alert). Khuyến nghị **giữ nguyên tên cột `keycloak_id`** ở MVP để tránh migration phá vỡ không cần thiết, và cấu hình Clerk Customize Session Token / JWT Template đính kèm `email` (`{{user.primary_email_address}}`) + `name` (`{{user.full_name}}`).
   - Các integration test (`handler/*_test.go`, `worker/cross_feature_e2e_test.go`): cập nhật lời gọi `NewJWKSClient(jwksURL)` cho khớp chữ ký mới.
3. **Frontend Next.js (`frontend/`)**:
   - `package.json`: chưa cài `next-auth` hay `@clerk/nextjs` (cần chủ dự án duyệt cài `@clerk/nextjs`).
   - `app/api/auth/[...nextauth]/route.ts`: chỉ là file placeholder 9 dòng → **gỡ bỏ hoàn toàn**.
   - `store/auth-store.tsx`, `lib/api/client.ts`, `app/layout.tsx`, `app/(auth)/login` & `register`: hiện dùng token thủ công `localStorage` → chuyển sang `<ClerkProvider>`, `middleware.ts` (`clerkMiddleware()`), lấy JWT qua `useAuth().getToken()` truyền `Authorization: Bearer <token>` vào `apiClient`.
4. **Cấu hình & CI**:
   - `.env.example`: gỡ nhóm `KEYCLOAK_*`; bổ sung `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY`, `CLERK_SECRET_KEY`, `CLERK_JWKS_URL`, `CLERK_ISSUER`, `CLOUDFLARE_TUNNEL_TOKEN`.
   - `.github/workflows/backend-ci.yml` & `frontend-ci.yml`: đã có đủ `lint`/`test`/`build`/`docker` (`push: false`), hiện chỉ trigger theo `pull_request` vào `main`.

---

### Clarification Gates

- [x] `S10-CL-01` (`APPROVED`): **Deployment Target & Auth Architecture Decision** — chốt mô hình **Hybrid Deployment + Clerk Auth**:
  - **Auth Provider**: Thay thế hoàn toàn Keycloak bằng **Clerk** (`@clerk/nextjs` trên Frontend; RS256 Public JWKS validation qua `CLERK_JWKS_URL` trên Go Backend). Loại bỏ `keycloak` & `keycloak-db` khỏi Docker Compose.
  - **Frontend**: Triển khai trên **Cloudflare Pages** (hoặc Vercel) từ nhánh Git, cấu hình biến môi trường Clerk và `NEXT_PUBLIC_API_URL` trỏ tới domain Backend qua Cloudflare Tunnel.
  - **Backend & State Layer**: Chạy cụm **4 service** (`postgres` PG16+TimescaleDB+PostGIS, `redis`, `backend-api`, `backend-worker`) bằng `docker-compose.prod.yml` trên máy chủ/local host cá nhân.
  - **Network & Public Access**: Dùng **Cloudflare Tunnel (`cloudflared`)** để expose `backend-api` ra Internet kèm SSL/TLS tự động, không mở port modem, không cần thẻ thanh toán.
- [x] `S10-CL-02` (`APPROVED`): **Recovery Scope Decision** — chốt phạm vi phục hồi trong MVP:
  - **Application Rollback**: quay lại tag/image container trước đó (`backend-api` / `backend-worker`) và kiểm chứng khởi động lại.
  - **Database Backup & Restore**: viết & kiểm thử script `pg_dump` / `pg_restore` trên **scratch DB tách biệt** (không đụng DB dữ liệu chính).
  - **Migration Rollback**: kiểm chứng `migrate down` có kiểm soát trên scratch DB.
  - **Ngoài phạm vi**: Disaster Recovery (DR) đa vùng, HA clustering.

---

### Implementation & Verification Tasks

- [x] `S10-T01` (`DONE`): **Docker Scaffold Refinement & Clerk Auth Migration** — đã hoàn tất và kiểm chứng đủ trên nhánh `feat/clerk-auth-docker-scaffold`:
  - **Docker Scaffold (`docker-compose.yml`, `frontend/Dockerfile`, `.env.example`)**: gỡ hoàn toàn `keycloak`, `keycloak-db`, `keycloak_db_data`; chuẩn hóa 4 service (`postgres`, `redis`, `backend-api`, `backend-worker`); chuyển `frontend/Dockerfile` sang `node:20-slim` khắc phục lỗi `lightningcss` musl trên Alpine. Xác minh: `docker compose config -q` sạch, `docker compose up` 4 service (`aqi-postgres` healthy, `aqi-redis` healthy, `aqi-backend-api` & `aqi-backend-worker` started), `docker build ./frontend` (`output: standalone`, 12/12 routes) → `FRONTEND_DOCKER_BUILD_PASS`.
  - **Backend Go Auth**: refactor `internal/auth/jwks_client.go` nhận trực tiếp `CLERK_JWKS_URL`, `config.go` (`CLERK_JWKS_URL`, `CLERK_ISSUER`), `token_verifier_test.go` (`TestTokenVerifier_ClerkWellKnownJWKS`); `gofmt`, `go vet ./...`, `go test -count=1 ./...` (6/6 package `ok`), Linux build `./cmd/api` & `./cmd/worker` → `PASS`.
  - **Frontend Next.js (`@clerk/nextjs` `^7.11.0`)**: xóa `app/api/auth/[...nextauth]/route.ts`, thêm `proxy.ts` (`clerkMiddleware()`), tích hợp `<ClerkProvider>`, `useAuth().getToken()` trong `auth-store.tsx` / `client.ts`, `/login` & `/register`; `npm run build` + `npx tsc --noEmit` + `npm run lint` → `PASS`.
- [x] `S10-T02` (`DONE`): **CI Pipeline Verification & Hardening** — đã cập nhật `.github/workflows/backend-ci.yml` & `frontend-ci.yml` (thêm trigger `push` lên `main`, sửa `concurrency`, thêm job `Validate Docker Compose` dùng `docker compose --env-file .env.example -f "$f" config -q`, giữ `push: false`, đồng bộ `node:20-slim`), xử lý lỗi `next/font/google` trên runner CI (`e25ee56`), và chủ dự án xác nhận cả `Backend CI` & `Frontend CI` xanh trên PR `feat/clerk-auth-docker-scaffold`.
- [x] `S10-T03` (`DONE` — cấu hình & hạ tầng cục bộ sẵn sàng; chờ điền secret thật cho live tunnel/Pages): **Deployment Configuration & Migration Execution**:
  - Tạo [docker-compose.prod.yml](file:///d:/Project/aqi-health-monitor/docker-compose.prod.yml) (4 service lõi bind `127.0.0.1` + hỗ trợ `AQI_IMAGE_TAG` rollback + profile `tunnel` cho `cloudflared`).
  - Xác minh `docker compose --env-file .env.example -f docker-compose.prod.yml config -q` và `--profile tunnel config -q` → `ALL_COMPOSE_CONFIGS_VALID`.
  - Xác minh logs runtime cụm container thật: `aqi-backend-api` listening `:8000`, `aqi-backend-worker` listening `redis:6379` với schedules `[fetch_readings:@hourly sync_stations:@daily]`.
  - Tạo tài liệu triển khai & bảng kiểm kê biến môi trường đã redact tại [10-DEPLOYMENT.md](file:///d:/Project/aqi-health-monitor/docs/10-DEPLOYMENT.md) (ghi nhận rõ các biến ngoài như `CLERK_*`, `WAQI_API_TOKEN`, `RESEND_API_KEY`, `VAPID_*`, `CLOUDFLARE_TUNNEL_TOKEN` hiện đang `MISSING_OR_PLACEHOLDER` trên `.env` local).
- [x] `S10-T04` (`DONE` — smoke cục bộ + đủ 3 bài recovery đã xác minh; live Clerk/Cloudflare Tunnel/Pages ghi nhận giới hạn chưa có key thật): **Deployment Smoke & Recovery Verification**:
  - **Local Docker Smoke & Application Container Rollback** (`docker-compose.prod.yml`):
    - Deploy `AQI_IMAGE_TAG=v2-rollback-test` → `SMOKE_OK [DEPLOY_V2]: HTTP=401` (`aqi-backend-api:v2-rollback-test`, `aqi-backend-worker:v2-rollback-test` `running`).
    - Rollback `AQI_IMAGE_TAG=v1-rollback-test` → `SMOKE_OK [ROLLBACK_V1]: HTTP=401` (`aqi-backend-api:v1-rollback-test`, `aqi-backend-worker:v1-rollback-test` `running`) → `S10_T04_APP_ROLLBACK_AND_SMOKE_PASS`. Đã khôi phục `:latest` và xóa tag tạm.
  - **DB Backup/Restore & Controlled Migration Rollback** ([verify-db-backup-restore.ps1](file:///d:/Project/aqi-health-monitor/scripts/verify-db-backup-restore.ps1)):
    - Chạy `migrate/migrate:v4.18.1` áp 12 migrations trên scratch DB `aqi_s10_bak_src`, seed `users` + PostGIS `stations` + TimescaleDB `aqi_readings`, `pg_dump` → khôi phục sang `aqi_s10_bak_dst` với `timescaledb_pre_restore()`/`timescaledb_post_restore()` → `RESTORE_DATA_VERIFIED: users=1, stations=1, readings=1, postgis_within_20km=1`.
    - Controlled migration rollback `down 2` (`12/d`, `11/d`) → `up` (`11/u`, `12/u`) → `S10_T04_DB_RECOVERY_PASS`. Đã xóa sạch 2 scratch DB.
  - **Giới hạn môi trường ghi nhận rõ**: chưa có key Clerk thật và `CLOUDFLARE_TUNNEL_TOKEN` nên chưa chạy smoke test qua public URL Cloudflare Pages ↔ Cloudflare Tunnel (sẽ kích hoạt ngay khi chủ dự án điền secret theo [10-DEPLOYMENT.md](file:///d:/Project/aqi-health-monitor/docs/10-DEPLOYMENT.md)).

---

### Deployment Readiness Gate

- [x] `S10-RG-01` / `S10-M01` (`APPROVED`): **Deployment Readiness Gate** — đã được chủ dự án phê duyệt sau khi hoàn tất toàn bộ `S10-T01`–`S10-T04` trên nhánh `feat/clerk-auth-docker-scaffold` (`Backend CI` & `Frontend CI` xanh, `docker-compose.prod.yml` + `10-DEPLOYMENT.md` + `scripts/verify-db-backup-restore.ps1` đã xác minh, đủ 3 bài recovery + local smoke pass; giới hạn chưa có key Clerk/Cloudflare thật cho public tunnel/Pages đã được ghi nhận và chấp thuận). Bước 10 hoàn thành.
