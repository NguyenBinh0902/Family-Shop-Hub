# Định dạng flow.json

Schema máy đọc: `docs/flows/flow.schema.json`. Checker: `cmd/flowcheck` (struct trong `flow.go`, luật trong `check.go`). Tài liệu này giải thích cách dùng từng phần.

## meta

| Trường | Ghi chú |
| --- | --- |
| `slug` | Bằng tên file, ví dụ `uc-12-nhap-hang` |
| `name`, `summary` | Tiếng Việt; summary 1–3 câu cho trang danh sách |
| `entrypoint` | `method`, `path` (có `/api/v1`), `operationId`; phải có trong `api/openapi.yaml` |
| `useCases`, `contexts` | Context đầu tiên là context chính của luồng (viewer dùng để chia cột) |
| `status` | `planned` (mọi node planned), `implemented` (không node nào planned), `partial`; checker bắt khớp |
| `updatedAt`, `commit` | Ngày `YYYY-MM-DD`; commit ngắn mà flow được trace từ đó |

## nodes

`kind`: `actor`, `external` (không có layer, không code), `handler`, `usecase`, `port`, `adapter`, `domain-service`, `entity`, `repository`, `db-table`.

`layer`: `adapter-in`, `application`, `domain`, `adapter-out`. Bảng DB và adapter sang context khác là `adapter-out`; app của context khác mà adapter gọi tới là `application` với `context` của nó.

Quy ước id: `user`, `h.*` handler, `uc.*` use case, `port.*`, `dom.*`, `ad.*` adapter xuyên context, `x.*` app của context khác, `repo.*`, `tbl.*`, `err.*` cho errors.

Node `implemented` cần `symbol` và `file`; `line` và `signature` (với hàm) do checker đòi và `flows-fix` điền dòng. Node `planned` có thể chỉ có `symbol` dự kiến.

### Cú pháp symbol

| Dạng | Ví dụ |
| --- | --- |
| Hàm | `internal/inventory/app.quantityStore` |
| Method con trỏ | `internal/inventory/app.(*Service).ReceiveStock` |
| Method giá trị | `internal/inventory/domain.PurchaseReceipt.Apply` |
| Type, var | `internal/inventory/domain.StockLevel`, `internal/inventory/domain.ErrStockOverflow` |
| Bảng | `table:purchase_receipts` với `file` là migration tạo bảng |
| Query sqlc | `query:GetPurchaseReceipt` với `file` trong `db/queries/` |

Phần trước dấu chấm đầu tiên sau dấu `/` cuối là thư mục package và phải là thư mục chứa `file`.

## edges

`order` là số bước (≥ 1), theo thứ tự code chạy trên luồng chính. Nhánh `alt` và `error` lấy `order` của bước nơi rẽ, nên viewer phát lại đúng chỗ. `condition` bắt buộc với `alt`/`error`. `group` (ví dụ `tx`) đặt cho các bước trong một transaction; khai trong `groups`.

Nhánh `error` vẽ từ node phát hiện lỗi về `user`, nhãn `<status> <CODE>`. Mỗi lỗi cũng ghi trong `errors`.

## entities, states

`entities[].symbol` trỏ struct; mỗi `fields[].name` phải là field của struct và `type` (nếu ghi) phải khớp kiểu trong code. `invariants[].rule` là mã BR. `relations[].kind`: `1-1`, `1-n`, `n-1`, `n-n`.

`states` (khi entity có máy trạng thái): `entity`, `from`, `to`, `trigger`, `guard`, `symbol` của hàm chuyển trạng thái.

## errors, rules

`errors[]`: `code` (khớp trường `Code:` của biến lỗi khi `symbol` là var `&kernel.Error{...}`), `status` HTTP 400–599, `title`, `condition`, `node`. `rules[]`: `id` (BR-xx, Q-xx, UC-xx hoặc nhãn ngắn), `text` tiếng Việt và `symbol` nơi quy tắc được thực thi.
