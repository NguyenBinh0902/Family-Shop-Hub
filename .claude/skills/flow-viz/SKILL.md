---
name: flow-viz
description: Create or update the interactive business-flow diagram (docs/flows/<slug>.flow.json) for one use case or endpoint of FamilyShop Hub. Use "plan" before implementing a new flow (all nodes planned, from the UC and the approved plan) and "sync" after a flow is implemented or changed (trace the real code, fill file/line/signature). Required by the Definition of Done in CLAUDE.md.
argument-hint: plan|sync <UC-xx hoặc "METHOD /path">
---

# /flow-viz

Viết hoặc cập nhật `docs/flows/<slug>.flow.json` cho một luồng, để viewer (`make flows`, http://localhost:8099/viewer/) vẽ được và `make flows-check` xác nhận nó khớp code.

Tham số: `plan <UC-xx | METHOD /path>` hoặc `sync <UC-xx | METHOD /path>`.

## Các bước

1. **Xác định luồng.** Tìm entrypoint trong `api/openapi.yaml` (path, method, operationId) và UC trong `docs/features/`. Slug = `uc-xx-<tên-ngắn-không-dấu>`. Nếu đã có file flow cho slug này, đọc nó trước và sửa tại chỗ.
2. **Lấy nội dung.**
   - `plan`: từ UC, quy tắc BR trong `docs/rules.md` và plan đã duyệt. Mọi node `"status": "planned"`, chỉ ghi `symbol` dự kiến, không `file`/`line`/`signature`.
   - `sync`: trace code thật theo `references/checklist.md`, layer theo layer. Mở từng file, không suy đoán. Node có code → `implemented`, ghi `symbol` và `file`.
3. **Viết JSON** theo `references/schema.md` (định dạng, quy ước id, cách đánh `order`, nhánh `alt`/`error`). Mẫu đầy đủ: `docs/flows/uc-12-nhap-hang.flow.json`, giải thích ở `references/example.md`.
4. **Kiểm tra.** Chạy `go run ./cmd/flowcheck`. Lỗi "thiếu signature, trong code là: …" thì chép chữ ký đó vào node. Sau đó `make flows-fix` (điền `line`, định dạng chuẩn, sinh `index.json`) rồi `make flows-check` phải xanh. Không sửa lỗi bằng cách xóa node hay đổi sang `planned`.
5. **Báo lại** link `http://localhost:8099/viewer/#/<slug>/flow` và tóm tắt luồng 5–7 dòng: các bước chính, transaction, nhánh lỗi, quy tắc then chốt. Với `plan`, dừng và chờ chủ repo duyệt trước khi code.

## Lưu ý

- `make flows-fix` chỉ sửa số dòng, định dạng và index. Symbol, signature, field, mã lỗi lệch là việc của `/flow-viz sync`.
- Mô tả, nhãn, điều kiện bằng tiếng Việt; symbol, id bằng tiếng Anh. Ghi mã BR/UC/Q vào `rules` của node và mục `rules` của flow.
- Mục CHƯA CHỐT trong `docs/` không đưa vào flow như đã có; ghi chú trong mô tả nếu cần.
