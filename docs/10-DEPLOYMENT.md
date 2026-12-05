# Hướng Dẫn Triển Khai Hybrid (`S10-CL-01` & `S10-T03`)

> Mô hình triển khai đã duyệt tại `S10-CL-01` (2026-12-05):
> - **Frontend (Next.js 16)**: Cloudflare Pages (hoặc Vercel) từ nhánh Git.
> - **Auth**: Clerk (`@clerk/nextjs` trên Frontend; RS256 JWKS trên Go API).
> - **Backend & State Layer**: Self-hosted Docker Compose ([docker-compose.prod.yml](file:///d:/Project/aqi-health-monitor/docker-compose.prod.yml)) gồm `postgres` (PG16 + TimescaleDB + PostGIS), `redis`, `backend-api`, `backend-worker`.
> - **Network & Public SSL/TLS**: Cloudflare Tunnel (`cloudflared` profile `tunnel`) — không mở port modem, tự động HTTPS.

---

## 1. Cấu hình Clerk (Bắt buộc trước khi chạy thật)

1. Tạo ứng dụng trên [Clerk Dashboard](https://dashboard.clerk.com/) và lấy:
   - `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` (`pk_test_...` / `pk_live_...`)
   - `CLERK_SECRET_KEY` (`sk_test_...` / `sk_live_...`)
   - `CLERK_JWKS_URL` (`https://<clerk-frontend-api>/.well-known/jwks.json`)
   - `CLERK_ISSUER` (`https://<clerk-frontend-api>`)
2. **Quan trọng (cho tính năng cảnh báo Email qua Resend)**:
   - Vào **Clerk Dashboard → Sessions → Customize session token**, bổ sung claims sau để Go API đồng bộ `users.email` và `users.full_name`:
     ```json
     {
       "email": "{{user.primary_email_address}}",
       "name": "{{user.full_name}}"
     }
     ```

---

## 2. Triển khai Backend & State Layer (Self-hosted Docker)

1. Sao chép [.env.example](file:///d:/Project/aqi-health-monitor/.env.example) thành `.env` (không commit `.env`) và điền đủ giá trị thật.
2. Khởi động 4 service lõi và áp đủ 12 cặp migration (`000001`–`000012`):
   ```bash
   docker compose -f docker-compose.prod.yml up -d --build
   migrate -path ./backend/migrations -database "postgres://${DB_USER}:${DB_PASSWORD}@127.0.0.1:5432/${DB_NAME}?sslmode=disable" up
   ```
3. Kiểm tra trạng thái & logs:
   ```bash
   docker compose -f docker-compose.prod.yml ps
   docker logs --tail 20 aqi-backend-api
   docker logs --tail 20 aqi-backend-worker
   ```

---

## 3. Expose Backend API qua Cloudflare Tunnel (`cloudflared`)

1. Vào **Cloudflare Zero Trust → Networks → Tunnels → Create a tunnel (Cloudflared)**.
2. Lấy token điền vào `CLOUDFLARE_TUNNEL_TOKEN` trong `.env`.
3. Thêm **Public Hostname** trỏ về internal Docker service:
   - **Subdomain / Domain**: ví dụ `api.yourdomain.com`
   - **Service**: `HTTP` → `backend-api:8000`
4. Cập nhật `CORS_ALLOWED_ORIGIN` trong `.env` bao gồm domain Frontend Cloudflare Pages (ví dụ `https://aqi-health-monitor.pages.dev,http://localhost:3000`).
5. Khởi động stack kèm profile `tunnel`:
   ```bash
   docker compose -f docker-compose.prod.yml --profile tunnel up -d
   ```

---

## 4. Triển khai Frontend trên Cloudflare Pages (hoặc Vercel)

- **Root directory**: `frontend`
- **Build command**: `npm run build`
- **Node.js version**: `20`
- **Environment Variables** (cấu hình trên Dashboard, không commit vào Git):
  - `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY`
  - `CLERK_SECRET_KEY`
  - `NEXT_PUBLIC_API_URL` = `https://api.yourdomain.com/api/v1`
  - `NEXT_PUBLIC_VAPID_PUBLIC_KEY` (cùng khóa public với Backend `VAPID_PUBLIC_KEY`)

---

## 5. Bảng Kiểm Kê Biến Môi Trường Đã Che Giá Trị (Redacted Env Inventory)

Trạng thái kiểm tra trên máy chủ cục bộ tại thời điểm `S10-T03` (2026-12-05 — tuyệt đối không in giá trị secret):

| Biến môi trường | Phạm vi | Nhạy cảm | Trạng thái local `.env` |
|---|---|---|---|
| `DB_USER` | Backend / Postgres | Secret | `SET (REDACTED)` |
| `DB_PASSWORD` | Backend / Postgres | Secret | `SET (REDACTED)` |
| `DB_NAME` | Backend / Postgres | Config | `SET (REDACTED)` |
| `REDIS_ADDR` | Backend / Worker | Config | `SET (REDACTED)` |
| `NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY` | Frontend (Public) | Public Key | `MISSING_OR_PLACEHOLDER` |
| `CLERK_SECRET_KEY` | Frontend Server | Secret | `MISSING_OR_PLACEHOLDER` |
| `CLERK_JWKS_URL` | Backend API | Config | `MISSING_OR_PLACEHOLDER` |
| `CLERK_ISSUER` | Backend API | Config | `MISSING_OR_PLACEHOLDER` |
| `NEXT_PUBLIC_API_URL` | Frontend (Public) | Public URL | `MISSING_OR_PLACEHOLDER` |
| `CORS_ALLOWED_ORIGIN` | Backend API | Config | `MISSING_OR_PLACEHOLDER` |
| `WAQI_API_TOKEN` | Backend Worker | Secret | `MISSING_OR_PLACEHOLDER` |
| `RESEND_API_KEY` | Backend Worker | Secret | `MISSING_OR_PLACEHOLDER` |
| `RESEND_FROM_EMAIL` | Backend Worker | Config | `MISSING_OR_PLACEHOLDER` |
| `VAPID_PUBLIC_KEY` / `NEXT_PUBLIC_VAPID_PUBLIC_KEY` | Backend + Frontend | Public Key | `MISSING_OR_PLACEHOLDER` |
| `VAPID_PRIVATE_KEY` | Backend Worker | Secret | `MISSING_OR_PLACEHOLDER` |
| `CLOUDFLARE_TUNNEL_TOKEN` | `cloudflared` | Secret | `MISSING_OR_PLACEHOLDER` |

---

## 6. Phục Hồi & Rollback (`S10-CL-02`)

1. **Application Container Rollback**:
   ```bash
   # Rollback về tag image đã kiểm chứng trước đó (không rebuild)
   AQI_IMAGE_TAG=<previous-tag> docker compose -f docker-compose.prod.yml up -d --no-build backend-api backend-worker
   ```
2. **Database Backup & Restore (`pg_dump` / `pg_restore` + TimescaleDB hooks)**:
   - Script kiểm thử tự động trên scratch DB (đã xác minh `S10-T04`):
     ```powershell
     .\scripts\verify-db-backup-restore.ps1
     ```
   - Chạy backup thủ công:
     ```bash
     docker exec aqi-postgres sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --no-privileges' > backup.sql
     ```
   - Khi khôi phục vào DB có TimescaleDB, gọi `SELECT timescaledb_pre_restore();` trước khi nạp dump và `SELECT timescaledb_post_restore();` sau khi nạp.
3. **Controlled Migration Rollback (`migrate down`)**:
   ```bash
   docker run --rm --network aqi-health-monitor_aqi-network \
     -v "${PWD}/backend/migrations:/migrations:ro" \
     migrate/migrate:v4.18.1 -path=/migrations \
     -database "postgres://${DB_USER}:${DB_PASSWORD}@postgres:5432/${DB_NAME}?sslmode=disable" down 1
   ```
