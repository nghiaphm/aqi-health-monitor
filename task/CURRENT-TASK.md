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
- [ ] `S10-T02` (`IN_PROGRESS`): **CI Pipeline Verification & Hardening** — đã cập nhật `.github/workflows/backend-ci.yml` & `frontend-ci.yml` (thêm trigger `push` lên `main`, sửa `concurrency`, thêm job `Validate Docker Compose` dùng `docker compose --env-file .env.example -f "$f" config -q`, giữ `push: false`, đồng bộ comment `node:20-slim`); còn lại: push nhánh & mở PR để xác minh bằng **workflow run thực trên GitHub Actions** (SHA + Run ID) và 1 lần **fail có kiểm soát** để chứng minh CI chặn đúng lỗi.
- [ ] `S10-T03` (`PENDING_APPROVAL`): **Deployment Configuration & Migration Execution** — cấu hình môi trường Hybrid Deployment và chạy migration:
  - Tạo `docker-compose.prod.yml` cho cụm Backend + State Layer (`postgres`, `redis`, `backend-api`, `backend-worker`, tùy chọn `cloudflared` service).
  - Cập nhật `.env.example` với bộ biến môi trường đầy đủ: Clerk (`NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY`, `CLERK_SECRET_KEY`, `CLERK_JWKS_URL`, `CLERK_ISSUER`), `WAQI_API_TOKEN`, `RESEND_API_KEY`, `RESEND_FROM_EMAIL`, `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `NEXT_PUBLIC_VAPID_PUBLIC_KEY`, `CORS_ALLOWED_ORIGIN`, `CLOUDFLARE_TUNNEL_TOKEN`.
  - Chạy migration `000001`–`000012` trên môi trường triển khai, khởi động cụm Docker + Cloudflare Tunnel và cấu hình biến môi trường Frontend trên Cloudflare Pages (hoặc Vercel).
  - Lập bảng kiểm kê biến môi trường đã redact (không hardcode hay commit secret thật).
  - Evidence: revision, migration version, trạng thái triển khai, redacted env inventory.
- [ ] `S10-T04` (`PENDING_APPROVAL`): **Deployment Smoke & Recovery Verification** — kiểm thử vận hành & phục hồi theo phạm vi `S10-CL-02`:
  - **Smoke test**: kiểm tra luồng thực tế qua Frontend (Cloudflare Pages) ↔ Cloudflare Tunnel (SSL/TLS) ↔ Backend API/Worker/Postgres/Redis (đăng nhập Clerk → `/me` → `/onboarding` → `/dashboard` → `/history` → `/alerts`).
  - **Recovery verification**:
    1. Application rollback: build 2 tag container (`v1`/`v2`), rollback từ `v2` về `v1` và xác minh service hoạt động lại bình thường.
    2. DB backup/restore: chạy script `pg_dump` / `pg_restore` trên **scratch DB**, xác minh toàn vẹn bảng/dữ liệu/TimescaleDB/PostGIS.
    3. Migration rollback: chạy `migrate down` có kiểm soát trên scratch DB và khôi phục lại.
  - Evidence: output endpoint/job, version + trạng thái DB, logs, kết quả từng bài test recovery (tách bạch app rollback vs DB recovery).

---

### Deployment Readiness Gate

- [ ] `S10-RG-01` / `S10-M01` (`NOT_EVALUATED`): **Deployment Readiness Gate** — phụ thuộc `S10-T01`–`S10-T04` và `S10-CL-01`/`S10-CL-02` (`APPROVED`); đạt đủ bằng chứng CI, Docker/Compose, Clerk auth, secret review, smoke test Hybrid Deployment và recovery verification; `0` lỗi triển khai chặn chưa xử lý và được chủ dự án ký duyệt.
