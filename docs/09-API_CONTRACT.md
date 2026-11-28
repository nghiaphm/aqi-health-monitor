# API Contract — AQI Health Monitor

> **Trạng thái**: Bước 6 (4 endpoint Vertical Slice ✅ Xong) → mở rộng đầy đủ theo từng Feature Group ở Bước 8 (`S08-FG-01`: `POST/DELETE /api/v1/push-subscriptions` ✅ Chốt; `S08-FG-03`: `GET /api/v1/aqi/history` ✅ Chốt; `S08-FG-04`: `GET /api/v1/alerts` ✅ Chốt).
>
> - Tên file vật lý: `docs/09-API_CONTRACT.md` — trong bảng `TASKS.md`/`CURRENT-TASK.md` gọi tắt là `API-CONTRACT.md`.
> - Nguồn đối chiếu bắt buộc (không tự suy đoán field/quy tắc nghiệp vụ ngoài các file này):
>   - `docs/02-BUSINESS-RULES.md` — con số, invariant, ngưỡng cảnh báo, cooldown/dedup, khoảng cách 20km, stale 2h/3h
>   - `docs/03-USER-FLOWS.md` — 7 luồng user & các nhánh rẽ phải xử lý được trên Frontend
>   - `docs/06-SYSTEM-FLOW.md` — thứ tự vận hành & các giai đoạn (onboarding, dashboard, worker nền)
>   - `docs/07-DATABASE_DESIGN.md` — khớp 1:1 migration `000001`→`000012`
>   - `docs/08-SA.docx` — kiến trúc hệ thống (modular monolith, `/api/v1`, Redis cache-aside, tầng handler→service→repository)
> - Khi 1 quyết định trong file này mâu thuẫn với tài liệu gốc: **sửa tài liệu gốc trước**, sau đó mới sửa contract — đúng nguyên tắc "tài liệu dẫn dắt code".

## Mục lục

1. [Tổng quan endpoints](#1-tổng-quan-endpoints)
2. [Quy ước chung](#2-quy-ước-chung)
   - [2.1 Versioning & Base URL](#21-versioning--base-url)
   - [2.2 Authentication](#22-authentication)
   - [2.3 Content-Type & quy tắc chung về JSON](#23-content-type--quy-tắc-chung-về-json)
   - [2.4 ID](#24-id)
   - [2.5 Timestamp](#25-timestamp)
   - [2.6 Tọa độ & khoảng cách](#26-tọa-độ--khoảng-cách)
   - [2.7 Enum value](#27-enum-value)
   - [2.8 AQI level code](#28-aqi-level-code)
   - [2.9 Format response thành công](#29-format-response-thành-công)
   - [2.10 Format response lỗi](#210-format-response-lỗi)
   - [2.11 Bảng mã lỗi nghiệp vụ & HTTP status](#211-bảng-mã-lỗi-nghiệp-vụ--http-status)
   - [2.12 Ký hiệu "chuỗi file tương tác"](#212-ký-hiệu-chuỗi-file-tương-tác)
3. [DTO tham chiếu dùng chung](#3-dto-tham-chiếu-dùng-chung)
4. [Endpoint chi tiết](#4-endpoint-chi-tiết)
   - [4.1 GET /api/v1/me](#41-get-apiv1me)
   - [4.2 POST /api/v1/health-profile](#42-post-apiv1health-profile)
   - [4.3 POST /api/v1/locations](#43-post-apiv1locations)
   - [4.4 GET /api/v1/aqi/current](#44-get-apiv1aqicurrent)
   - [4.5 POST /api/v1/push-subscriptions](#45-post-apiv1push-subscriptions)
   - [4.6 DELETE /api/v1/push-subscriptions](#46-delete-apiv1push-subscriptions)
   - [4.7 GET /api/v1/aqi/history](#47-get-apiv1aqihistory)
   - [4.8 GET /api/v1/alerts](#48-get-apiv1alerts)
5. [Đối chiếu với USER-FLOWS (7 flow)](#5-đối-chiếu-với-user-flows-7-flow)
6. [Quyết định & backlog sau Bước 6](#6-quyết-định--backlog-sau-bước-6)

---

## 1. Tổng quan endpoints

| # | Method & Path | Mục đích | User Flow gốc |
| --- | --- | --- | --- |
| 1 | `GET /api/v1/me` | Trạng thái hiện tại của user: identity + health profile + threshold + danh sách vị trí (đủ để FE quyết định Onboarding/Dashboard) | Flow 1, 2, 5 |
| 2 | `POST /api/v1/health-profile` | Upsert hồ sơ sức khỏe + ngưỡng cảnh báo theo user (dùng cho Onboarding lẫn chỉnh hồ sơ/ngưỡng sau này) | Flow 2, 3 |
| 3 | `POST /api/v1/locations` | Upsert vị trí theo `label` (`current`/`home`) — GPS hoặc nhập tay | Flow 2 |
| 4 | `GET /api/v1/aqi/current` | AQI hiện tại tại 1 vị trí đã lưu của user (màn hình Dashboard) | Flow 5 |
| 5 | `POST /api/v1/push-subscriptions` | Đăng ký/làm mới Web Push subscription của trình duyệt cho user | Flow 4 |
| 6 | `DELETE /api/v1/push-subscriptions` | Tắt mềm (`is_active = false`) Web Push subscription theo `endpoint` của user | Flow 4 |
| 7 | `GET /api/v1/aqi/history` | Chuỗi lịch sử AQI gộp theo `time_bucket` (`7d` → `6 hours`, `30d` → `1 day`) cho 1 vị trí đã lưu của user (màn hình History) | Flow 6 |
| 8 | `GET /api/v1/alerts` | Danh sách lịch sử cảnh báo đã gửi/thử gửi của chính user (`alerts_log`, phân trang + lọc `channel`/`status`) | Flow 7 |

Ghi chú phạm vi: Toàn bộ 7 User Flow của MVP đã có API contract tương ứng.

---

## 2. Quy ước chung

### 2.1 Versioning & Base URL

- Mọi request đi qua prefix **`/api/v1`** (versioning theo path — theo `08-SA.docx` mục 3.2).
- Base URL ở local: `http://localhost:8000` (backend-api). Frontend gọi qua `NEXT_PUBLIC_API_URL`.
- Không dùng header `Accept-Version` ở MVP — version path là chuẩn duy nhất.
- Trừ khi có ghi chú riêng, mọi response là `application/json; charset=utf-8`.

### 2.2 Authentication

- Tất cả 4 endpoint yêu cầu **Bearer token** (JWT do Keycloak cấp qua NextAuth ở Frontend):

```
Authorization: Bearer <access_token>
```

- Backend verify JWT qua JWKS (không tự lưu password). Claims dùng: `sub` → `keycloak_id` nội bộ, `email`, `name` (`08-SA.docx` mục 5.1).
- Luồng đồng bộ user: nếu `keycloak_id` chưa có trong `users`, backend **upsert tự động** rồi gắn `user_id` nội bộ vào request context (`06-SYSTEM-FLOW.md` Giai đoạn 1) — các handler/service chỉ làm việc với `user_id` nội bộ.
- Token thiếu/sai/đã hết hạn → `401 UNAUTHORIZED`.

### 2.3 Content-Type & quy tắc chung về JSON

- Yêu cầu: gửi kèm header `Content-Type: application/json` với body là JSON object.
- Key dùng **`snake_case`**.
- Kiểu dữ liệu theo JSON chuẩn: string, number, boolean, object, array, `null`. **Không** dùng `null` thay cho trường bắt buộc bị thiếu — thiếu trường bắt buộc = `400 VALIDATION_ERROR`.
- Trường optional khi không có giá trị: trả `null` (giữ key) — trừ trường hợp đã ghi rõ "bỏ key".

### 2.4 ID

- Mọi resource ID (`user`, `health_profile`, `alert_threshold`, `location`, `station`, `push_subscription`, `alert_log`) là **UUID v4**, truyền/nhận dưới dạng **string**.
- Format chuẩn: `xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx` (hex, lowercase). Backend sinh bằng `gen_random_uuid()` (DB) / `google/uuid` (Go).
- Không expose ID gốc bên thứ ba (VD: `waqi_station_id`) làm ID của API — theo đúng `07-DATABASE_DESIGN.md` mục 3.5.

### 2.5 Timestamp

- Mọi timestamp theo **ISO 8601 / RFC 3339**, **UTC**, luôn kèm ký tự `Z` (không dùng offset giờ địa phương).
- Ví dụ: `2026-09-07T02:00:00Z`.
- Quy ước tên field: tạo/cập nhật → `created_at`, `updated_at`; thời điểm đo AQI → `measured_at`.
- Backend có thể trả phần phân số giây (millisecond) — Frontend nên parse bằng `Date.parse` (chuẩn) thay vì string thủ công.
- So sánh "độ mới của dữ liệu" ở Frontend luôn tính trên UTC.

### 2.6 Tọa độ & khoảng cách

- `latitude`, `longitude`: số thập phân theo độ (WGS84).
- Phạm vi hợp lệ: `latitude ∈ [-90, 90]`, `longitude ∈ [-180, 180]`. Ngoài phạm vi → `400 VALIDATION_ERROR` (theo `08-SA.docx` mục 5.2 — bắt buộc validate tọa độ trước khi chạm PostGIS).
- Lưu trữ làm tròn **6 chữ số thập phân**.
- Lưu ý mapping DB: PostGIS `GEOGRAPHY(Point, 4326)` lưu theo thứ tự `(lng, lat)` — nhưng contract API **luôn** trao đổi dưới dạng object `{ "latitude": …, "longitude": … }`, việc đổi thứ tự là chi tiết implementation của repository.
- `distance_m`: khoảng cách, đơn vị **mét**, kiểu integer.

### 2.7 Enum value

| Enum | Giá trị hợp lệ | Ghi chú |
| --- | --- | --- |
| `condition_type` | `none` \| `asthma` \| `allergic_rhinitis` | `02-BUSINESS-RULES.md` mục 1 |
| `age_group` | `child` \| `adult` \| `elderly` | |
| `sensitivity_level` | `normal` \| `high` | Mặc định `normal` nếu không gửi |
| `location.label` | `current` \| `home` | Upsert theo `(user_id, label)` |
| `location.city` | `null` \| free string ≤ 100 ký tự | Khuyến nghị `hanoi` \| `ho-chi-minh-city` (khớp scope MVP); **không** ràng buộc cứng — DB không CHECK |
| `aqi.level` | xem [2.8](#28-aqi-level-code) | Backend tính từ giá trị AQI |

### 2.8 AQI level code

Mapping AQI → level machine code (định nghĩa ở đây để Backend và Frontend dùng chung 1 bộ giá trị; màu sắc/label VN Frontend map theo token `docs/05-DESIGN-DECISIONS.md`):

| Khoảng AQI | `level` | Nhãn VN | Token màu FE |
| --- | --- | --- | --- |
| 0–50 | `good` | Tốt | `aqi-good` |
| 51–100 | `moderate` | Trung bình | `aqi-moderate` |
| 101–150 | `unhealthy_sensitive` | Kém | `aqi-unhealthySensitive` |
| 151–200 | `unhealthy` | Xấu | `aqi-unhealthy` |
| 201–300 | `very_unhealthy` | Rất xấu | `aqi-veryUnhealthy` |
| > 300 | `hazardous` | Nguy hiểm | `aqi-hazardous` |

> Lưu ý: code API dùng `snake_case` (`unhealthy_sensitive`, `very_unhealthy`) — khác tên token camelCase ở FE. Ranh giới 50/100/150/200/300 phải khớp `RESEARCH.md`, `DESIGN-DECISIONS.md` và bảng này (đổi 1 nơi → đổi cả 3 nơi).

### 2.9 Format response thành công

- Response 2xx trả **trực tiếp resource JSON** — **không** bọc thêm envelope `{data: …}` hay `{success: …}`.
- 4 endpoint của slice đều là thao tác trả 1 resource:
  - `GET /me`, `GET /aqi/current` → `200 OK` + object.
  - `POST /health-profile`, `POST /locations` → **`200 OK`** + object kết quả (không dùng `201`): vì đây là **upsert idempotent** (create lẫn update), client không cần phân biệt "mới tạo" hay "đã cập nhật"; body phản ánh trạng thái cuối sau khi lưu.
- Không có response rỗng (`204`) trong phạm vi 4 endpoint này.

### 2.10 Format response lỗi

- Mọi lỗi (không phải 2xx) trả về **1 envelope duy nhất**:

```json
{
  "error": {
    "code": "THRESHOLD_TOO_LOW",
    "message": "Ngưỡng cảnh báo không được dưới 50 (AQI dưới mức 'Trung bình' sẽ gây cảnh báo liên tục).",
    "details": [
      { "field": "custom_threshold_aqi", "reason": "min=50" }
    ]
  }
}
```

| Field | Kiểu | Bắt buộc | Mô tả |
| --- | --- | --- | --- |
| `error.code` | string | ✅ | Mã lỗi máy đọc được (bảng [2.11](#211-bảng-mã-lỗi-nghiệp-vụ--http-status)). FE branch theo `code`, không theo message. |
| `error.message` | string | ✅ | Mô tả ngắn cho user (tiếng Việt). |
| `error.details` | array | ⬜ | Chỉ hiện diện khi `VALIDATION_ERROR` (1 phần tử cho mỗi field sai); gồm `field` + `reason`. |

Quy tắc cho Frontend: client API layer **giải mã envelope trước**, map `code` → UI state (VD: `NO_DATA` → màn "chưa có dữ liệu", không phải toast lỗi chung) — xem chi tiết từng endpoint.

### 2.11 Bảng mã lỗi nghiệp vụ & HTTP status

Mọi mã lỗi dưới đây đều **đối chiếu được với tài liệu gốc** — không đặt thêm case ngoài tài liệu.

| Code | HTTP | Ý nghĩa | Endpoint nào trả (trong 4 endpoint) | Nguồn tài liệu |
| --- | --- | --- | --- | --- |
| `UNAUTHORIZED` | 401 | Token thiếu / không hợp lệ / hết hạn — không xác định được user | Tất cả | `06-SYSTEM-FLOW.md` GĐ1; `03-USER-FLOWS.md` Flow 1 ("đăng nhập thất bại") |
| `VALIDATION_ERROR` | 400 | Payload sai cấu trúc/kiểu/giá trị: sai enum, thiếu field bắt buộc, `lat`/`lng` ngoài khoảng, `threshold_aqi > 500`, không phải số nguyên, URL/key push không hợp lệ, `limit`/`offset`/`channel`/`status` sai… Kèm `details[]`. | `POST /health-profile`, `POST /locations`, `GET /aqi/current`, `GET /aqi/history`, `POST/DELETE /push-subscriptions`, `GET /alerts` | `08-SA.docx` mục 5.2 (input validation, đặc biệt tọa độ GPS); `03-USER-FLOWS.md` Flow 3 ("giá trị nhập không hợp lệ"); CHECK `0–500` trong `07-DATABASE_DESIGN.md` mục 3.3 |
| `THRESHOLD_TOO_LOW` | 422 | `custom_threshold_aqi < 50` — yêu cầu hợp lệ về cấu trúc nhưng vi phạm ràng buộc nghiệp vụ. **Không** tự clamp lại giá trị. | `POST /health-profile` | `02-BUSINESS-RULES.md` mục 1 ("từ chối giá trị dưới 50… Trả lỗi rõ ràng cho Frontend hiển thị, không âm thầm clamp") |
| `PROFILE_NOT_FOUND` | 404 | Thao tác **yêu cầu hồ sơ đã tồn tại** nhưng user chưa có `health_profile` | Không endpoint nào trong 4 endpoint này (xem mục [6](#6-quyết-định--backlog-sau-bước-6)) — dự kiến cho endpoint profile/threshold riêng ở Bước 7/8 | `02-BUSINESS-RULES.md` mục 0 (invariant profile); `03-USER-FLOWS.md` Flow 2 |
| `LOCATION_NOT_FOUND` | 404 | `location_id` không tồn tại / không thuộc user; hoặc user **không có vị trí nào** để resolve mặc định | `GET /aqi/current` | `03-USER-FLOWS.md` Flow 5 ("chưa có vị trí đã lưu") |
| `NO_STATION_COVERAGE` | 404 | Không có trạm `is_active` nào trong bán kính **20 km** quanh vị trí → coi như "chưa có dữ liệu khu vực này" | `GET /aqi/current` | `02-BUSINESS-RULES.md` mục 3 (20 km) |
| `NO_DATA` | 404 | Có trạm hợp lệ nhưng **chưa từng có** `aqi_readings` nào (worker chưa chạy / trạm mới thêm) | `GET /aqi/current` | `03-USER-FLOWS.md` Flow 5 ("cache Redis miss và TimescaleDB chưa có dữ liệu") |
| `DATA_STALE` | 422 | Có reading nhưng **quá cũ** (muộn hơn **3 giờ** so với hiện tại) — không đủ tin cậy để trả giá trị "hiện tại" | `GET /aqi/current` | `02-BUSINESS-RULES.md` mục 3 (stale > 3h — gấp 3 chu kỳ fetch) |
| `SUBSCRIPTION_NOT_FOUND` | 404 | `endpoint` không tồn tại hoặc không thuộc user hiện tại khi hủy/tắt Web Push | `DELETE /push-subscriptions` | `03-USER-FLOWS.md` Flow 4; `07-DATABASE_DESIGN.md` mục 3.7 (`push_subscriptions`) |

Nhóm HTTP status được dùng có chủ đích:

- `400` — input sai (schema/format/enum/giá trị vùng).
- `401` — chưa xác thực.
- `404` — "thứ được hỏi đến không tồn tại/không có" (profile, location, coverage, dữ liệu chưa từng có).
- `422` — request hợp lệ nhưng **trạng thái nghiệp vụ** không cho phép xử lý (ngưỡng quá thấp, dữ liệu cũ).
- `5xx` — lỗi server (không định nghĩa code riêng ở slice này; FE hiển thị lỗi chung + retry).

### 2.12 Ký hiệu "chuỗi file tương tác"

Mỗi endpoint có 1 mục **"Chuỗi file tương tác"** liệt kê đúng thứ tự các file tham gia từ Frontend xuống DB, theo mô tả dạng:

```
[FE] file gọi API → [cmd/api] route → [middleware] auth → [handler] → [service] → [repository] → [Postgres / Redis]
```

Các file backend đã scaffold (nội dung sẽ viết ở Bước 7). Quy ước tầng theo `02-BUSINESS-RULES.md` mục 6 và `08-SA.docx` mục 3.1:

- **Handler** (`internal/handler/*.go`): parse request, validate đầu vào, đóng gói response/error envelope. **Không** chứa logic nghiệp vụ.
- **Service** (`internal/service/*.go`): toàn bộ business rules/invariant — enforce tại tầng này.
- **Repository** (`internal/repository/*_repo.go`): SQL thuần (PostGIS/TimescaleDB), trả domain model.
- **Redis** (`internal/database/redis.go`): cache-aside AQI.

---

## 3. DTO tham chiếu dùng chung

### 3.1. `Location` (user_locations)

| Field | Kiểu | Mô tả |
| --- | --- | --- |
| `id` | string (UUID) | ID vị trí |
| `label` | enum | `current` \| `home` |
| `latitude` | number | WGS84, 6 số lẻ |
| `longitude` | number | WGS84, 6 số lẻ |
| `city` | string \| null | `hanoi` \| `ho-chi-minh-city` (khuyến nghị) hoặc null |
| `created_at` | string (ISO) | Thời điểm tạo (upsert giữ nguyên) |

### 3.2. `HealthProfile` (health_profiles)

| Field | Kiểu | Mô tả |
| --- | --- | --- |
| `id` | string (UUID) | ID hồ sơ |
| `condition_type` | enum | `none` \| `asthma` \| `allergic_rhinitis` |
| `age_group` | enum | `child` \| `adult` \| `elderly` |
| `sensitivity_level` | enum | `normal` \| `high` |
| `created_at` / `updated_at` | string (ISO) | |

### 3.3. `AlertThreshold` (alert_thresholds)

| Field | Kiểu | Mô tả |
| --- | --- | --- |
| `id` | string (UUID) | ID ngưỡng |
| `threshold_aqi` | integer | Giá trị ngưỡng (0–500) |
| `is_custom` | boolean | `true` = user tự đặt; `false` = tính theo ma trận mặc định |
| `updated_at` | string (ISO) | |

### 3.4. `UserState` (aggregate của GET /me)

= user + `health_profile` + `alert_threshold` + `locations[]`. Chi tiết ở [4.1](#41-get-apiv1me).

### 3.5. `CurrentAqi` (aggregate của GET /aqi/current)

= `location` + `station` + `reading` + `advice`. Chi tiết ở [4.4](#44-get-apiv1aqicurrent).

### 3.6. `PushSubscription` (push_subscriptions)

| Field | Kiểu | Mô tả |
| --- | --- | --- |
| `id` | string (UUID) | ID đăng ký |
| `endpoint` | string | URL push service của trình duyệt (`https://...`) |
| `is_active` | boolean | Trạng thái hoạt động (`true` khi mới đăng ký / làm mới; `false` khi user tắt hoặc push service trả 404/410) |
| `last_failed_at` | string (ISO) \| null | Thời điểm gửi push thất bại gần nhất; được reset về `null` khi re-register thành công |
| `created_at` | string (ISO) | Thời điểm tạo bản ghi |

*(Lưu ý bảo mật: `p256dh_key` và `auth_key` là write-only từ client, không trả lại trong response.)*

### 3.7. `AlertLogItem` (alerts_log)

| Field | Kiểu | Mô tả |
| --- | --- | --- |
| `id` | string (UUID) | ID bản ghi trong `alerts_log` |
| `aqi` | integer | Chỉ số AQI tại thời điểm kích hoạt cảnh báo (`alerts_log.aqi_value`) |
| `level` | enum | Phân cấp 6 mức EPA theo [2.8](#28-aqi-level-code) dựa trên `aqi` |
| `channel` | enum | Kênh gửi: `"web_push"` \| `"email"` |
| `status` | enum | Kết quả gửi hệ thống ghi nhận: `"sent"` \| `"failed"` (`"sent"` **không** đồng nghĩa bằng chứng user đã đọc/nhận) |
| `sent_at` | string (ISO UTC) | Thời điểm hệ thống ghi nhận nỗ lực gửi (`TIMESTAMPTZ`, RFC3339 UTC) |
| `station` | object | Trạm kích hoạt (`id`, `name`, `city`) từ `JOIN stations` |
| `location` | object \| null | Vị trí user tương ứng (`id`, `label`, `city`) từ `LEFT JOIN user_locations`; trả `null` nếu `location_id IS NULL` (`ON DELETE SET NULL`) |

---

## 4. Endpoint chi tiết

### 4.1 GET /api/v1/me

**Mục đích**: trả trạng thái tổng hợp của user để FE quyết định điều hướng (Onboarding vs Dashboard) và prefill các màn Profile/Settings/Locations mà không cần thêm GET endpoint trong slice này.

**Auth**: ✅ Bearer token.

**Chuỗi file tương tác**:

```
[frontend] useCurrentUser hook / lib/api/user.ts
  → GET /api/v1/me (Bearer token)
[backend]
  1. cmd/api/main.go                    — route group /api/v1, gắn auth middleware
  2. internal/middleware/auth_middleware.go
        — đọc Authorization header, verify JWT qua token_verifier.go + jwks_client.go
        — lấy claims {sub, email, name}; tìm/tạo user nội bộ; gắn user_id vào context
  3. internal/handler/user_handler.go   — GetMe(): đọc user_id từ context, gọi service, đóng envelope
  4. internal/service/user_sync_service.go — GetUserState(userID):
        a. đảm bảo user tồn tại (FindOrCreate theo keycloak_id — upsert)
        b. gom state: profile + threshold hiệu lực + danh sách locations
  5. internal/repository/
        user_repo.go                 — FindByKeycloakID / Create
        health_profile_repo.go       — FindByUserID
        alert_threshold_repo.go      — FindByUserID (lấy 1 ngưỡng duy nhất đang hiệu lực)
        location_repo.go             — FindAllByUserID
  6. PostgreSQL                       — bảng users, health_profiles, alert_thresholds, user_locations
[backend] → 200 JSON UserState (hoặc 401)
```

**Response — 200 OK**:

```json
{
  "id": "8e3a4b1f-6d20-4e6a-9b0d-2f1a7c9d3e55",
  "email": "nguyen.van.a@example.com",
  "full_name": "Nguyễn Văn A",
  "created_at": "2026-09-07T02:00:00Z",
  "health_profile": {
    "id": "b2f0a8c1-3d44-4e9a-8c10-5b7f2d9e1a20",
    "condition_type": "asthma",
    "age_group": "adult",
    "sensitivity_level": "normal",
    "created_at": "2026-09-07T02:10:00Z",
    "updated_at": "2026-09-07T02:10:00Z"
  },
  "alert_threshold": {
    "id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
    "threshold_aqi": 100,
    "is_custom": false,
    "updated_at": "2026-09-07T02:10:00Z"
  },
  "locations": [
    {
      "id": "6f9d0e2c-4b5a-4c7d-9e1a-2b3c4d5e6f70",
      "label": "current",
      "latitude": 21.030578,
      "longitude": 105.854208,
      "city": "hanoi",
      "created_at": "2026-09-07T02:15:00Z"
    }
  ]
}
```

**Bảng field**:

| Field | Kiểu | Bắt buộc | Mô tả |
| --- | --- | --- | --- |
| `id` | string (UUID) | ✅ | User nội bộ |
| `email` | string | ✅ | Đồng bộ từ Keycloak claim `email` |
| `full_name` | string \| null | ✅ (có thể null) | Từ claim `name`; `null` nếu Keycloak không có |
| `created_at` | string (ISO) | ✅ | |
| `health_profile` | `HealthProfile` \| null | ✅ | `null` = chưa Onboarding |
| `alert_threshold` | `AlertThreshold` \| null | ✅ | `null` khi chưa có profile/ngưỡng |
| `locations` | array[`Location`] | ✅ | Luôn là array; rỗng nếu chưa có vị trí |

**Nhánh FE xử lý được từ response**:

| Điều kiện | FE hành động | Flow gốc |
| --- | --- | --- |
| `health_profile == null` | Chuyển sang **Onboarding** (gồm cả user mới lần đầu đăng nhập) | Flow 1, 2 |
| `health_profile != null` và `locations.length == 0` | Vào **Dashboard hạn chế** + CTA "bổ sung vị trí" (không gọi `/aqi/current`) | Flow 2, 5 |
| `health_profile != null` và `locations.length > 0` | Vào **Dashboard đầy đủ**, prefill Profile/Settings/Locations từ aggregate | Flow 5 |

**Lỗi**: `401 UNAUTHORIZED`. (Không bao giờ trả `PROFILE_NOT_FOUND` — thiếu hồ sơ là trạng thái hợp lệ, biểu diễn bằng `health_profile: null`.)

---

### 4.2 POST /api/v1/health-profile

**Mục đích**: tạo/cập nhật hồ sơ sức khỏe và ngưỡng cảnh báo theo user.

- Dùng cho **Onboarding** (Flow 2): gửi `condition_type` + `age_group` (không gửi `custom_threshold_aqi`) → backend tính ngưỡng mặc định theo ma trận, `is_custom = false`.
- Dùng cho **chỉnh hồ sơ / chỉnh ngưỡng** (Flow 3, từ màn Settings): gửi lại **toàn bộ payload** kèm `custom_threshold_aqi` → `is_custom = true`.
- Là **upsert idempotent**: 1 user chỉ có 1 profile (DB UNIQUE) và **1 ngưỡng hiệu lực** — service phải update-in-place theo user, không tạo thêm row (`02-BUSINESS-RULES.md` mục 0). An toàn để retry.

**Auth**: ✅ Bearer token.

**Chuỗi file tương tác**:

```
[frontend] lib/api/health-profile.ts (health-profile-form.tsx, threshold-slider.tsx)
  → POST /api/v1/health-profile (Bearer token)
[backend]
  1. cmd/api/main.go                    — route /api/v1/health-profile, auth middleware
  2. internal/middleware/auth_middleware.go — verify JWT, gắn user_id
  3. internal/handler/health_profile_handler.go — Upsert():
        - decode & validate cấu trúc (enum, kiểu số, threshold trong 50–500 → VALIDATION_ERROR)
        - validate nghiệp vụ threshold < 50 → THRESHOLD_TOO_LOW (KHÔNG clamp)
  4. internal/service/health_profile_service.go — UpsertProfile(userID, payload):
        a. nếu custom_threshold_aqi == null → tính mặc định theo ma trận
           (condition_type + age_group + sensitivity_level; clamp 50–300)
        b. upsert health_profiles theo user_id (transaction)
        c. upsert alert_thresholds theo user_id — update-in-place, set is_custom tương ứng
        (ma trận 18 tổ hợp là constant trong service, không lưu DB)
  5. internal/repository/
        health_profile_repo.go      — UpsertByUserID
        alert_threshold_repo.go     — UpsertByUserID
  6. PostgreSQL                     — bảng health_profiles, alert_thresholds (1 transaction)
[backend] → 200 JSON profile + threshold (hoặc error envelope)
```

**Request body**:

```json
{
  "condition_type": "asthma",
  "age_group": "adult",
  "sensitivity_level": "high",
  "custom_threshold_aqi": 80
}
```

**Bảng field request**:

| Field | Kiểu | Bắt buộc | Ràng buộc / Mô tả |
| --- | --- | --- | --- |
| `condition_type` | enum | ✅ | `none` \| `asthma` \| `allergic_rhinitis` |
| `age_group` | enum | ✅ | `child` \| `adult` \| `elderly` |
| `sensitivity_level` | enum | ⬜ | Thu thập trực tiếp tại Onboarding bước 1 (segmented control 'Bình thường' / 'Nhạy cảm hơn'). Vẫn giữ optional ở tầng API + mặc định normal nếu client không gửi — phòng trường hợp gọi API trực tiếp bỏ qua field này. |
| `custom_threshold_aqi` | integer | ⬜ | Phạm vi **50–500**. Bỏ trống → tính mặc định theo ma trận, `is_custom=false`. Gửi kèm → `is_custom=true`. |

**Response — 200 OK** (upsert, trả trạng thái cuối):

```json
{
  "id": "b2f0a8c1-3d44-4e9a-8c10-5b7f2d9e1a20",
  "condition_type": "asthma",
  "age_group": "adult",
  "sensitivity_level": "high",
  "created_at": "2026-09-07T02:10:00Z",
  "updated_at": "2026-09-07T02:10:00Z",
  "alert_threshold": {
    "id": "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
    "threshold_aqi": 80,
    "is_custom": true,
    "updated_at": "2026-09-07T02:10:00Z"
  }
}
```

Ví dụ khi **không gửi** `custom_threshold_aqi` (`asthma` + `adult` + `normal`) → backend tự tính = `100`, trả `"threshold_aqi": 100, "is_custom": false`.

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | Sai enum, thiếu `condition_type`, `custom_threshold_aqi` = 501 hoặc không phải số nguyên |
| 422 | `THRESHOLD_TOO_LOW` | `custom_threshold_aqi` = 49 (dưới 50 — sẽ cảnh báo liên tục, không clamp) |
| 401 | `UNAUTHORIZED` | Token không hợp lệ |

**Nhánh FE xử lý**: dựa vào `error.code` hiển thị lỗi dưới field tương ứng (dùng `details[].field`); thành công → đọc `alert_threshold.is_custom`/`threshold_aqi` để hiển thị lại Settings.

---

### 4.3 POST /api/v1/locations

**Mục đích**: upsert vị trí theo `label`. Dùng cho cả GPS (label `current`) lẫn nhập địa chỉ tay (label `home`) trong Onboarding / quản lý vị trí.

**Auth**: ✅ Bearer token.

**Chuỗi file tương tác**:

```
[frontend] lib/api/locations.ts (location-picker.tsx, use-current-location.ts)
  → POST /api/v1/locations (Bearer token)
[backend]
  1. cmd/api/main.go                    — route /api/v1/locations, auth middleware
  2. internal/middleware/auth_middleware.go — verify JWT, gắn user_id
  3. internal/handler/location_handler.go — Upsert():
        - validate label ∈ {current, home}
        - validate lat ∈ [-90,90], lng ∈ [-180,180] (bắt buộc trước khi chạm PostGIS)
        - validate city: null hoặc string ≤ 100 ký tự (trim, lowercase)
  4. internal/service/location_service.go — UpsertByUserAndLabel(userID, payload):
        - enforce invariant "1 user tối đa 1 vị trí mỗi label" → upsert theo (user_id, label),
          KHÔNG insert vô điều kiện (02-BUSINESS-RULES.md mục 0)
  5. internal/repository/location_repo.go — UpsertByUserAndLabel:
        - ST_MakePoint(lng, lat) / ST_SetSRID(..., 4326) → cột geom
  6. PostgreSQL/PostGIS               — bảng user_locations
[backend] → 200 JSON Location (hoặc error envelope)
```

**Request body**:

```json
{
  "label": "home",
  "latitude": 20.999375,
  "longitude": 105.811219,
  "city": "hanoi"
}
```

**Bảng field request**:

| Field | Kiểu | Bắt buộc | Ràng buộc / Mô tả |
| --- | --- | --- | --- |
| `label` | enum | ✅ | `current` \| `home` |
| `latitude` | number | ✅ | `[-90, 90]` |
| `longitude` | number | ✅ | `[-180, 180]` |
| `city` | string \| null | ⬜ | ≤ 100 ký tự; khuyến nghị `hanoi` \| `ho-chi-minh-city`. Nguồn: reverse-geocode phía FE hoặc null nếu không xác định |

**Response — 200 OK** (upsert; nếu `(user, label)` đã tồn tại → cập nhật tọa độ/city và trả row cũ với `created_at` giữ nguyên):

```json
{
  "id": "6f9d0e2c-4b5a-4c7d-9e1a-2b3c4d5e6f70",
  "label": "home",
  "latitude": 20.999375,
  "longitude": 105.811219,
  "city": "hanoi",
  "created_at": "2026-09-07T02:15:00Z"
}
```

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | `latitude = 95`, `label = "work"`, `city` > 100 ký tự, thiếu `longitude` |
| 401 | `UNAUTHORIZED` | Token không hợp lệ |

**Nhánh FE xử lý**: Flow 2 — GPS thành công / nhập tay thành công → nhận `Location` mới; sau đó có thể gọi `GET /me` để cập nhật trạng thái hoặc đi thẳng Dashboard.

---

### 4.4 GET /api/v1/aqi/current

**Mục đích**: trả AQI "hiện tại" tại 1 vị trí đã lưu của user (Dashboard). Vị trí được chọn bằng `location_id` hoặc mặc định là label `current`.

**Auth**: ✅ Bearer token.

**Chuỗi file tương tác**:

```
[frontend] lib/api/aqi.ts → (dashboard page / use-aqi.ts)
  → GET /api/v1/aqi/current?location_id=<uuid> (Bearer token)
[backend]
  1. cmd/api/main.go                    — route /api/v1/aqi/current, auth middleware
  2. internal/middleware/auth_middleware.go — verify JWT, gắn user_id
  3. internal/handler/aqi_handler.go — GetCurrent():
        - parse & validate location_id (format UUID) → VALIDATION_ERROR nếu sai
  4. internal/service/aqi_service.go — GetCurrent(userID, locationID?):
        a. xác định location: theo location_id (phải thuộc user) HOẶC mặc định label 'current'
           → location_repo.FindByIDAndUser / FindByUserAndLabel
           → không có → LOCATION_NOT_FOUND
        b. tìm trạm active gần nhất ≤ 20 km → station_repo.FindNearestWithin(lat, lng, 20000m)
           → không có trạm → NO_STATION_COVERAGE
        c. đọc cache Redis key `aqi:current:{station_id}` (database/redis.go):
           - hit → dùng reading đã cache (TTL 15–30 phút, < chu kỳ fetch 1h)
           - miss → aqi_reading_repo.GetLatest(station_id) → nếu có → ghi cache
        d. đánh giá dữ liệu:
           - chưa từng có reading nào → NO_DATA
           - reading.measured_at cũ hơn 3 giờ → DATA_STALE (không dùng số liệu cũ cho "hiện tại")
           - ngược lại → tính level + advice, trả 200
  5. internal/repository/
        location_repo.go / station_repo.go (PostGIS: ST_DWithin, trả kèm distance)
        aqi_reading_repo.go (TimescaleDB: lấy row mới nhất theo (station_id, time DESC))
  6. PostgreSQL (PostGIS + TimescaleDB) + Redis (cache-aside)
[backend] → 200 JSON CurrentAqi (hoặc error envelope)
```

**Request — query parameter**:

| Param | Bắt buộc | Mô tả |
| --- | --- | --- |
| `location_id` | ⬜ | UUID của vị trí user đã lưu. Bỏ trống → dùng location có `label = current`. Nếu user không có vị trí nào → `LOCATION_NOT_FOUND`. |

**Response — 200 OK**:

```json
{
  "location": {
    "id": "6f9d0e2c-4b5a-4c7d-9e1a-2b3c4d5e6f70",
    "label": "current",
    "latitude": 21.030578,
    "longitude": 105.854208,
    "city": "hanoi"
  },
  "station": {
    "id": "c4a9e5f1-2b7d-4f0a-9c3e-8d6b2a1f4e70",
    "name": "Cầu Giấy, Hà Nội",
    "city": "hanoi",
    "distance_m": 1240
  },
  "reading": {
    "aqi": 152,
    "level": "unhealthy",
    "measured_at": "2026-09-07T01:00:00Z",
    "dominant_pollutant": "pm25",
    "pollutants": {
      "pm25": 89.4,
      "pm10": null,
      "o3": null,
      "no2": null,
      "so2": null,
      "co": null
    }
  },
  "advice": {
    "summary": "Chất lượng không khí ở mức Xấu — bắt đầu ảnh hưởng tới toàn bộ người dân, nhóm nhạy cảm bị ảnh hưởng nghiêm trọng hơn.",
    "actions": [
      "Hạn chế ra ngoài khi không cần thiết",
      "Đeo khẩu trang N95 nếu phải ra đường",
      "Đóng cửa sổ và bật máy lọc không khí"
    ]
  }
}
```

**Bảng field**:

| Field | Kiểu | Bắt buộc | Mô tả |
| --- | --- | --- | --- |
| `location` | object | ✅ | Vị trí đã dùng để tra cứu (bỏ field `created_at`) |
| `location.id` / `label` / `latitude` / `longitude` / `city` | | ✅ | Như [3.1](#31-location-user_locations) |
| `station.id` | string (UUID) | ✅ | Station nội bộ (không phải WAQI id) |
| `station.name` | string | ✅ | Tên trạm hiển thị (VD: "Cầu Giấy, Hà Nội") |
| `station.city` | string \| null | ✅ | |
| `station.distance_m` | integer | ✅ | Khoảng cách từ location tới trạm (mét), luôn ≤ 20000 |
| `reading.aqi` | integer | ✅ | AQI tổng hợp |
| `reading.level` | enum | ✅ | Xem [2.8](#28-aqi-level-code) — để FE map màu/nhãn không cần tự phân loại lại |
| `reading.measured_at` | string (ISO) | ✅ | Thời điểm đo (cột `time` trong `aqi_readings`) |
| `reading.dominant_pollutant` | string \| null | ✅ | `pm25` \| `pm10` \| `o3` \| `no2` \| `so2` \| `co` \| null |
| `reading.pollutants` | object | ✅ | Luôn đủ 6 key; thiếu chỉ số phụ → `null` (không ảnh hưởng khả năng cảnh báo — `02-BUSINESS-RULES.md` mục 3) |
| `advice.summary` | string | ✅ | Khuyến nghị tổng hợp (backend sinh theo mức AQI — `06-SYSTEM-FLOW.md` GĐ5) |
| `advice.actions` | array[string] | ✅ | Danh sách hành động gợi ý |

**Quy tắc "dữ liệu có thể chưa cập nhật" (2 giờ)** — xử lý ở FE:

- Backend chỉ chặn dữ liệu cũ **> 3 giờ** (`DATA_STALE`).
- Với dữ liệu **2–3 giờ** tuổi, API vẫn trả `200` + `reading.measured_at`; FE tự so sánh `measured_at` với giờ hiện tại, nếu ≥ 2 giờ hiển thị nhãn **"Dữ liệu có thể chưa cập nhật"** (`02-BUSINESS-RULES.md` mục 3 — ngưỡng UI 2h thấp hơn ngưỡng stale 3h để báo sớm cho user).

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | `location_id` không đúng format UUID |
| 401 | `UNAUTHORIZED` | Token không hợp lệ |
| 404 | `LOCATION_NOT_FOUND` | `location_id` không tồn tại / không thuộc user; hoặc user không có location `current` khi không truyền `location_id` |
| 404 | `NO_STATION_COVERAGE` | Không có trạm active trong 20 km → FE hiển thị "chưa có dữ liệu khu vực này" |
| 404 | `NO_DATA` | Trạm hợp lệ nhưng chưa từng có reading (worker chưa chạy) → FE hiển thị trạng thái "chưa có dữ liệu" |
| 422 | `DATA_STALE` | Reading mới nhất cũ hơn 3 giờ → FE hiển thị "dữ liệu chưa cập nhật / thử lại sau" |

---

### 4.5 POST /api/v1/push-subscriptions

**Mục đích**: đăng ký mới hoặc làm mới Web Push subscription của trình duyệt cho user hiện tại (Flow 4, Bước 8 `S08-FG-01`).

**Auth**: ✅ Bearer token.

**Chuỗi file tương tác**:

```
[frontend] lib/hooks/use-push-subscription.ts / lib/api/push.ts (Profile / Settings toggle)
  → POST /api/v1/push-subscriptions (Bearer token)
[backend]
  1. cmd/api/main.go                       — route POST /api/v1/push-subscriptions, auth middleware
  2. internal/middleware/auth_middleware.go — verify JWT, gắn claims
  3. internal/handler/push_handler.go      — Upsert():
        - decode & validate endpoint (HTTPS URL, ≤ 2048 chars),
          p256dh_key & auth_key (non-empty, no whitespace, ≤ 255 chars, base64/base64url hợp lệ)
  4. internal/service/push_subscription_service.go — UpsertSubscription(claims, input):
        - FindOrCreate user theo keycloak_id
        - upsert atomic theo endpoint (re-activate is_active=true, reset last_failed_at=NULL;
          nếu endpoint trùng của user khác trên cùng trình duyệt → reassign về user hiện tại)
  5. internal/repository/push_subscription_repo.go — UpsertByEndpoint
  6. PostgreSQL                            — bảng push_subscriptions
[backend] → 200 JSON PushSubscription (hoặc error envelope)
```

**Request body** *(FE map từ `PushSubscription.toJSON()`: `endpoint`, `keys.p256dh` → `p256dh_key`, `keys.auth` → `auth_key`)*:

```json
{
  "endpoint": "https://fcm.googleapis.com/fcm/send/example-token",
  "p256dh_key": "BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM",
  "auth_key": "tBHItJI5svbpez7KI4CCXg"
}
```

**Bảng field request**:

| Field | Kiểu | Bắt buộc | Ràng buộc / Mô tả |
| --- | --- | --- | --- |
| `endpoint` | string | ✅ | Trim whitespace; URL `https://` hợp lệ có host, độ dài `1..2048` ký tự |
| `p256dh_key` | string | ✅ | Không rỗng, không chứa khoảng trắng, `≤ 255` ký tự, decode base64/base64url hợp lệ (bytes > 0) |
| `auth_key` | string | ✅ | Không rỗng, không chứa khoảng trắng, `≤ 255` ký tự, decode base64/base64url hợp lệ (bytes > 0) |

**Hành vi Re-registration & Conflict (`UNIQUE(endpoint)`)**:

- **Cùng user đăng ký lại** (retry, đổi key, hoặc từng bị soft-disable `is_active = false`): cập nhật `p256dh_key`, `auth_key`, đặt lại `is_active = true`, `last_failed_at = NULL`, giữ nguyên `id` và `created_at`.
- **Khác user nhưng cùng `endpoint`** (user khác đăng nhập trên cùng trình duyệt): **reassign `user_id`** sang user hiện tại, cập nhật keys, đặt `is_active = true`, `last_failed_at = NULL` — tránh gửi nhầm cảnh báo của tài khoản cũ trên trình duyệt hiện tại.

**Response — 200 OK** *(upsert idempotent, không echo lại `p256dh_key` / `auth_key`)*:

```json
{
  "id": "d4e5f6a7-b8c9-4d0e-9f1a-2b3c4d5e6f70",
  "endpoint": "https://fcm.googleapis.com/fcm/send/example-token",
  "is_active": true,
  "last_failed_at": null,
  "created_at": "2026-11-14T14:55:00Z"
}
```

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | JSON không hợp lệ, thiếu field bắt buộc, `endpoint` không phải `https://`, key > 255 ký tự hoặc sai base64/base64url |
| 401 | `UNAUTHORIZED` | Token không hợp lệ |

---

### 4.6 DELETE /api/v1/push-subscriptions

**Mục đích**: tắt mềm (`is_active = false`) 1 Web Push subscription thuộc user hiện tại khi người dùng gạt tắt thông báo đẩy trong cài đặt (Wireframe 06).

**Auth**: ✅ Bearer token.

**Chuỗi file tương tác**:

```
[frontend] lib/hooks/use-push-subscription.ts / lib/api/push.ts
  → DELETE /api/v1/push-subscriptions (Bearer token)
[backend]
  1. cmd/api/main.go                       — route DELETE /api/v1/push-subscriptions, auth middleware
  2. internal/middleware/auth_middleware.go — verify JWT, gắn claims
  3. internal/handler/push_handler.go      — Deactivate(): decode & validate endpoint (HTTPS URL, ≤ 2048)
  4. internal/service/push_subscription_service.go — DeactivateSubscription(claims, endpoint):
        - FindOrCreate user theo keycloak_id
        - soft-disable WHERE user_id = $1 AND endpoint = $2 → nếu không có row → ErrPushSubscriptionNotFound
  5. internal/repository/push_subscription_repo.go — DeactivateByUserAndEndpoint
  6. PostgreSQL                            — bảng push_subscriptions
[backend] → 200 JSON PushSubscription (is_active = false) hoặc 404 SUBSCRIPTION_NOT_FOUND
```

**Request body**:

```json
{
  "endpoint": "https://fcm.googleapis.com/fcm/send/example-token"
}
```

**Response — 200 OK**:

```json
{
  "id": "d4e5f6a7-b8c9-4d0e-9f1a-2b3c4d5e6f70",
  "endpoint": "https://fcm.googleapis.com/fcm/send/example-token",
  "is_active": false,
  "last_failed_at": null,
  "created_at": "2026-11-14T14:55:00Z"
}
```

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | JSON không hợp lệ hoặc `endpoint` thiếu/sai định dạng `https://` |
| 401 | `UNAUTHORIZED` | Token không hợp lệ |
| 404 | `SUBSCRIPTION_NOT_FOUND` | `endpoint` không tồn tại hoặc không thuộc user hiện tại |

---

### 4.7 GET /api/v1/aqi/history

> Đã chốt qua **`S08-FG-03-CL-01`**.

**Mục đích**: Lấy chuỗi lịch sử AQI theo khoảng `7d` hoặc `30d` tại trạm active gần nhất (≤ 20 km) tương ứng với 1 vị trí của user để vẽ biểu đồ xu hướng (Flow 6).

**Chuỗi file tương tác**:

`handler/aqi_handler.go` (`GetHistory`) → `service/aqi_service.go` (`GetHistory`, gọi `UserSyncer.FindOrCreate` → `location_repo` → `station_repo.FindNearestWithin` → `aqi_reading_repo.GetHistoryBuckets`)

**Query parameters**:

| Param | Kiểu | Bắt buộc | Mặc định | Quy tắc |
| --- | --- | --- | --- | --- |
| `range` | string (enum) | ❌ | `"7d"` | Chỉ chấp nhận `"7d"` hoặc `"30d"`; giá trị khác → `400 VALIDATION_ERROR` |
| `location_id` | string (UUID) | ❌ | vị trí `label = "current"` của user | Nếu truyền: phải đúng UUID (`400 VALIDATION_ERROR`) và phải thuộc user hiện tại (`404 LOCATION_NOT_FOUND`). Nếu bỏ trống: lấy location `label = "current"`, không có → `404 LOCATION_NOT_FOUND` |

**Quy tắc gộp bucket (TimescaleDB `time_bucket`)**:

- Khoảng truy vấn: `[now - 7d, now]` với `range=7d`; `[now - 30d, now]` với `range=30d` (UTC).
- Kích thước bucket (`bucket_interval`):
  - `range=7d` → `'6 hours'` (`time_bucket('6 hours', time)`)
  - `range=30d` → `'1 day'` (`time_bucket('1 day', time)`)
- Chỉ trả các bucket thực sự có reading (sắp xếp `bucket_start ASC`), không nội suy hay chèn điểm 0 cho khoảng trống.
- Không áp quy tắc `DATA_STALE` (> 3 giờ) vì đây là dữ liệu lịch sử nhiều ngày.

**Response `200 OK` (có dữ liệu)**:

```json
{
  "location": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "label": "current",
    "latitude": 21.0285,
    "longitude": 105.8542,
    "city": "Hà Nội"
  },
  "station": {
    "id": "770e8400-e29b-41d4-a716-446655440022",
    "name": "Cầu Giấy, Hà Nội",
    "city": "Hà Nội",
    "distance_m": 1850
  },
  "range": "7d",
  "bucket_interval": "6 hours",
  "from": "2026-11-08T13:30:00Z",
  "to": "2026-11-15T13:30:00Z",
  "points": [
    {
      "bucket_start": "2026-11-14T12:00:00Z",
      "avg_aqi": 112,
      "min_aqi": 98,
      "max_aqi": 135,
      "level": "unhealthy_sensitive",
      "sample_count": 5
    }
  ]
}
```

**Response `200 OK` (Empty state — có location và trạm hợp lệ, chưa có reading nào trong khoảng đã chọn)**:

- Trả `200 OK` với cùng cấu trúc `location`, `station`, `range`, `bucket_interval`, `from`, `to` và `"points": []` (mảng rỗng, **không** `null`, **không** trả `404 NO_DATA`). FE dựa vào `points.length === 0` để hiển thị trạng thái rỗng thay vì vẽ biểu đồ trống.

**Bảng field**:

| Field | Kiểu | Bắt buộc | Mô tả |
| --- | --- | --- | --- |
| `location` | object | ✅ | Vị trí đã chọn (`id`, `label`, `latitude`, `longitude`, `city`) |
| `station` | object | ✅ | Trạm active gần nhất trong 20 km (`id`, `name`, `city`, `distance_m`) |
| `range` | enum | ✅ | `"7d"` \| `"30d"` |
| `bucket_interval` | string | ✅ | `"6 hours"` (với `7d`) \| `"1 day"` (với `30d`) |
| `from` / `to` | string (ISO UTC) | ✅ | Mốc bắt đầu và kết thúc cửa sổ truy vấn |
| `points` | array[object] | ✅ | Danh sách bucket theo `bucket_start ASC` (mảng `[]` nếu chưa có dữ liệu) |
| `points[].bucket_start` | string (ISO UTC) | ✅ | Mốc bắt đầu bucket do TimescaleDB `time_bucket` trả |
| `points[].avg_aqi` | integer | ✅ | Trung bình làm tròn `ROUND(AVG(aqi))::int` |
| `points[].min_aqi` | integer | ✅ | Giá trị nhỏ nhất trong bucket |
| `points[].max_aqi` | integer | ✅ | Giá trị lớn nhất trong bucket |
| `points[].level` | enum | ✅ | Phân cấp theo [2.8](#28-aqi-level-code) dựa trên `avg_aqi` |
| `points[].sample_count` | integer | ✅ | Số reading gốc trong bucket |

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | `range` khác `7d`/`30d` hoặc `location_id` sai định dạng UUID |
| 401 | `UNAUTHORIZED` | Token thiếu hoặc không hợp lệ |
| 404 | `LOCATION_NOT_FOUND` | `location_id` không tồn tại / không thuộc user; hoặc user chưa có vị trí `current` khi bỏ trống `location_id` |
| 404 | `NO_STATION_COVERAGE` | Không có trạm active nào trong bán kính 20 km quanh location |

---

### 4.8 GET /api/v1/alerts

> Đã chốt qua **`S08-FG-04-CL-01`**.

**Mục đích**: Lấy danh sách lịch sử các lần hệ thống đã gửi / thử gửi cảnh báo AQI cho chính user hiện tại (Flow 7, Wireframe 07). Thao tác **chỉ đọc (read-only)**, không thay đổi dữ liệu `alerts_log`.

**Auth**: ✅ Bearer token.

**Ownership & Per-user Isolation**:

- Luôn lọc `WHERE a.user_id = $1` theo `user_id` nội bộ resolve từ JWT `sub` (`UserSyncer.FindOrCreate`).
- Không nhận `user_id` từ query param — user A tuyệt đối không thể truy cập bản ghi cảnh báo của user B.

**Chuỗi file tương tác**:

```
[frontend] lib/api/alerts.ts (app/(dashboard)/alerts/page.tsx)
  → GET /api/v1/alerts?limit=20&offset=0[&channel=...][&status=...] (Bearer token)
[backend]
  1. cmd/api/main.go                       — route GET /api/v1/alerts, auth middleware
  2. internal/middleware/auth_middleware.go — verify JWT, gắn claims
  3. internal/handler/alert_handler.go     — List(): parse & validate limit/offset/channel/status
  4. internal/service/alert_history_service.go — ListByUser(claims, filter):
        - FindOrCreate user theo keycloak_id
        - truy vấn alerts_log JOIN stations LEFT JOIN user_locations + COUNT(*) tổng số dòng khớp
        - map aqi_value → level theo service.AQILevel
  5. internal/repository/alert_log_repo.go — ListByUserID (ORDER BY sent_at DESC, id DESC)
  6. PostgreSQL                            — bảng alerts_log, stations, user_locations
[backend] → 200 JSON { items, pagination } (hoặc error envelope)
```

**Query parameters**:

| Param | Kiểu | Bắt buộc | Mặc định | Quy tắc |
| --- | --- | --- | --- | --- |
| `limit` | integer | ❌ | `20` | Số bản ghi mỗi trang, nằm trong `[1..100]`; ngoài khoảng hoặc không phải số nguyên → `400 VALIDATION_ERROR` |
| `offset` | integer | ❌ | `0` | Vị trí bắt đầu, phải `>= 0`; âm hoặc không phải số nguyên → `400 VALIDATION_ERROR` |
| `channel` | string (enum) | ❌ | *(tất cả)* | Nếu truyền: chỉ chấp nhận `"web_push"` hoặc `"email"`; giá trị khác → `400 VALIDATION_ERROR` |
| `status` | string (enum) | ❌ | *(tất cả: cả `sent` & `failed`)* | Nếu truyền: chỉ chấp nhận `"sent"` hoặc `"failed"`; giá trị khác → `400 VALIDATION_ERROR` |

**Ngữ nghĩa `status` & `channel` (bắt buộc giữ đúng trên UI)**:

- Mặc định khi không truyền `status`, API trả về **cả `sent` lẫn `failed`** để đảm bảo minh bạch lịch sử gửi.
- `status = "sent"` phản ánh nhà cung cấp thông báo (Web Push service / Resend Email) đã tiếp nhận yêu cầu gửi từ hệ thống — **không** đồng nghĩa bằng chứng user đã nhận hoặc đã đọc thông báo.
- `status = "failed"` phản ánh nỗ lực gửi của hệ thống thất bại sau khi đã thử theo chính sách retry của `S08-FG-02`.

**Response `200 OK` (có dữ liệu)**:

```json
{
  "items": [
    {
      "id": "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d",
      "aqi": 168,
      "level": "unhealthy",
      "channel": "web_push",
      "status": "sent",
      "sent_at": "2026-11-28T07:05:00Z",
      "station": {
        "id": "770e8400-e29b-41d4-a716-446655440022",
        "name": "Cầu Giấy, Hà Nội",
        "city": "Hà Nội"
      },
      "location": {
        "id": "550e8400-e29b-41d4-a716-446655440000",
        "label": "current",
        "city": "Hà Nội"
      }
    }
  ],
  "pagination": {
    "limit": 20,
    "offset": 0,
    "total": 1,
    "has_more": false
  }
}
```

**Response `200 OK` (Empty state — user chưa từng có cảnh báo nào hoặc không có bản ghi khớp bộ lọc)**:

- Trả `200 OK` với `"items": []` (mảng rỗng, **không** `null`) và `"pagination": { "limit": 20, "offset": 0, "total": 0, "has_more": false }`. FE hiển thị Empty State theo User Flow 7 thay vì bảng trống.

**Bảng field response**:

| Field | Kiểu | Bắt buộc | Mô tả |
| --- | --- | --- | --- |
| `items` | array[`AlertLogItem`] | ✅ | Danh sách bản ghi sắp xếp `sent_at DESC, id DESC` (mảng `[]` nếu rỗng) |
| `pagination.limit` | integer | ✅ | Giá trị `limit` đã áp dụng |
| `pagination.offset` | integer | ✅ | Giá trị `offset` đã áp dụng |
| `pagination.total` | integer | ✅ | Tổng số bản ghi khớp filter của user |
| `pagination.has_more` | boolean | ✅ | `true` nếu `offset + len(items) < total`, ngược lại `false` |

**Lỗi**:

| HTTP | Code | Ví dụ điều kiện |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | `limit` ngoài `[1..100]`, `offset < 0`, `channel` khác `web_push`/`email`, hoặc `status` khác `sent`/`failed` |
| 401 | `UNAUTHORIZED` | Token thiếu hoặc không hợp lệ |

---

## 5. Đối chiếu với USER-FLOWS (7 flow)

Đảm bảo **mọi nhánh rẽ trong USER-FLOWS đều có response field / error code tương ứng** để FE xử lý. Cột "Field/Code FE dùng" ghi đúng dữ liệu FE cần đọc để rẽ nhánh.

| Flow | Nhánh rẽ | Endpoint phục vụ | Field/Code FE dùng | Ghi chú |
| --- | --- | --- | --- | --- |
| **1. Đăng ký/Đăng nhập** | Đăng nhập Keycloak thất bại | — (Keycloak/NextAuth, ngoài backend) | — | Xử lý hoàn toàn ở FE |
| | Lần đầu đăng nhập (chưa có `keycloak_id`) | `GET /me` | backend upsert user tự động; `health_profile == null` | FE → Onboarding |
| | Đã từng đăng nhập | `GET /me` | `health_profile != null` | FE → Dashboard |
| **2. Onboarding** | Đã có `health_profile` (quay lại app) | `GET /me` | `health_profile != null` → bỏ qua Onboarding | |
| | Tạo hồ sơ sức khỏe | `POST /health-profile` | `200` + `alert_threshold.threshold_aqi`, `is_custom` | |
| | Nhập hồ sơ không hợp lệ | `POST /health-profile` | `400 VALIDATION_ERROR` / `422 THRESHOLD_TOO_LOW` | FE hiện lỗi dưới field |
| | Từ chối GPS → nhập địa chỉ tay | `POST /locations` | `200` + `Location` | Nhập `label: "home"` |
| | Bỏ qua cả 2 cách nhập vị trí | `GET /me` | `locations: []` | Vào Dashboard hạn chế + CTA bổ sung vị trí |
| **3. Tùy chỉnh ngưỡng** | Giá trị không hợp lệ (< 50) | `POST /health-profile` | `422 THRESHOLD_TOO_LOW` | FE giữ nguyên giá trị cũ |
| | Giá trị không hợp lệ khác (> 500 / sai kiểu) | `POST /health-profile` | `400 VALIDATION_ERROR` (+ `details[].field`) | FE giữ nguyên giá trị cũ |
| | Lưu thành công | `POST /health-profile` | `200` + `alert_threshold.is_custom == true` | |
| **4. Web Push** | Trình duyệt không hỗ trợ Push API / từ chối Notification | — (FE-only trước khi gọi API) | Trạng thái trình duyệt (`PushManager`, `Notification.permission`) | FE thông báo không hỗ trợ (gợi ý Email) hoặc hướng dẫn bật quyền |
| | Bật / đồng bộ thông báo đẩy | `POST /push-subscriptions` | `200` + `PushSubscription` (`is_active == true`) | Lưu/làm mới subscription; dùng `NEXT_PUBLIC_VAPID_PUBLIC_KEY` |
| | Tắt thông báo đẩy | `DELETE /push-subscriptions` | `200` + `PushSubscription` (`is_active == false`) (hoặc bỏ qua `404 SUBSCRIPTION_NOT_FOUND`) | Soft-disable phía server song song `subscription.unsubscribe()` trên trình duyệt |
| **5. Dashboard** | Chưa đăng nhập | `GET /me`, `GET /aqi/current` | `401 UNAUTHORIZED` | FE redirect login |
| | Chưa có vị trí đã lưu | `GET /me` | `locations: []` | FE hiện CTA Onboarding (không gọi `/aqi/current`) |
| | Cache Redis miss + TimescaleDB chưa có dữ liệu | `GET /aqi/current` | `404 NO_DATA` | FE trạng thái "chưa có dữ liệu" |
| | Reading 2–3 giờ tuổi | `GET /aqi/current` | `200` + `reading.measured_at` (≥ 2h so với now) | FE nhãn "Dữ liệu có thể chưa cập nhật" |
| | Reading quá cũ (> 3 giờ) | `GET /aqi/current` | `422 DATA_STALE` | FE trạng thái "chưa có dữ liệu mới" |
| | Không có trạm trong 20 km | `GET /aqi/current` | `404 NO_STATION_COVERAGE` | FE "chưa có dữ liệu khu vực này" |
| | Có dữ liệu đầy đủ | `GET /aqi/current` | `200` + `reading.aqi`, `reading.level`, `advice` | FE vẽ gauge/badge/map/khuyến nghị |
| **6. History** | Có dữ liệu trong khoảng `7d`/`30d` | `GET /aqi/history` | `200` + `points[]` (`bucket_start`, `avg_aqi`, `min_aqi`, `max_aqi`, `level`) | FE vẽ biểu đồ line/area dùng `AqiBadge` trong tooltip |
| | Không có dữ liệu trong khoảng đã chọn | `GET /aqi/history` | `200` + `points: []` | FE hiển thị empty state rõ ràng, giữ bộ chọn `7d`/`30d` |
| | Lỗi vị trí / không có trạm | `GET /aqi/history` | `404 LOCATION_NOT_FOUND` / `NO_STATION_COVERAGE` | FE hướng dẫn bổ sung vị trí hoặc báo chưa phủ trạm |
| **7. Alerts** | Có lịch sử cảnh báo (`sent` / `failed`) | `GET /alerts` | `200` + `items[]` (`aqi`, `level`, `channel`, `status`, `sent_at`, `station`, `location`) + `pagination` | FE hiển thị danh sách kèm AQI badge, kênh, trạng thái trung thực (`sent` = đã gửi hệ thống, `failed` = gửi thất bại) |
| | Danh sách rỗng | `GET /alerts` | `200` + `items: []`, `pagination.total == 0` | FE hiển thị trạng thái rỗng theo User Flow 7 thay vì bảng trống |
| | Lọc theo `channel`/`status` sai hoặc chưa đăng nhập | `GET /alerts` | `400 VALIDATION_ERROR` / `401 UNAUTHORIZED` | FE báo lỗi rõ ràng hoặc redirect login |

> Kết luận đối chiếu: Toàn bộ các nhánh của cả 7 User Flow (Flow 1–7) đều đã có API contract và field/code phản hồi đầy đủ.

---

## 6. Quyết định & backlog sau Bước 6

**Quyết định đã chốt (thuộc Bước 6):**

1. Versioning theo path `/api/v1`; success trả resource trực tiếp; lỗi luôn dùng envelope `{error: {code, message, details?}}` ([2.9](#29-format-response-thành-công), [2.10](#210-format-response-lỗi)).
2. ID = UUID v4 string; timestamp = ISO 8601/RFC 3339 UTC (`Z`).
3. `POST /health-profile` và `POST /locations` là **upsert idempotent**, trả `200 OK` + trạng thái cuối (không `201`).
4. Ngưỡng cảnh báo được đổi qua `POST /health-profile` (gửi lại full payload kèm `custom_threshold_aqi`) vì slice chưa có endpoint `PATCH` riêng; FE phải gửi kèm `custom_threshold_aqi` nếu muốn **giữ** ngưỡng custom khi sửa hồ sơ (không gửi → tính lại mặc định).
5. `/aqi/current` chặn dữ liệu cũ **> 3h** bằng `DATA_STALE`; nhãn "có thể chưa cập nhật" cho dữ liệu **2–3h** do FE tự suy từ `reading.measured_at`.
6. `PROFILE_NOT_FOUND` được định nghĩa trong taxonomy nhưng **không endpoint nào trong 4 endpoint này trả** — dành cho các endpoint profile/threshold riêng ở Bước 7/8 (sẽ bổ sung khi mở rộng contract).

**Backlog / việc phải làm ở Bước 7–8:**

- Implement 4 endpoint đúng chuỗi file đã liệt kê + Ingestion Worker tối thiểu.
- Xác nhận Keycloak Realm/Client trước khi code `auth_middleware.go`.
- Chạy thử `migrate up` đủ 11 migration, verify bằng `\dt` trong `psql`.
- Mở rộng contract khi thêm endpoint ở Bước 8: `POST/DELETE /api/v1/push-subscriptions` (✅ đã chốt ở `S08-FG-01-CL-01`), còn lại `GET /api/v1/aqi/history` (Flow 6), `GET /api/v1/alerts` (Flow 7), và các endpoint profile/threshold (nơi dùng `PROFILE_NOT_FOUND`).
