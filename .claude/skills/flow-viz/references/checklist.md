# Checklist trace một luồng (sync)

Đi từ ngoài vào trong, mở từng file. Ghi lại symbol, file và việc nó làm trong luồng này, không phải mọi việc nó làm.

1. **Entrypoint:** operationId trong `api/openapi.yaml` → method cùng tên trên `Handler` trong `internal/<ctx>/adapter/http/`. Ghi middleware chặn trước (ví dụ `tenant.Middleware`).
2. **Handler:** đổi request sang input domain thế nào, gọi use case nào, trả status nào cho từng kết quả (201/200…).
3. **Use case** (`internal/<ctx>/app/`): thứ tự các lời gọi; đâu là ranh giới transaction (`InTx`, `InReadTx`); hàm phụ đáng thành node riêng (kiểm tra quyền, kiểm tra tham chiếu).
4. **Port:** mỗi interface trong `ports.go` mà use case gọi → node `port.*`.
5. **Adapter:** repository postgres của context (`adapter/postgres`) và adapter sang context khác (`adapter/<ctx khác>`, ADR-0004). Với adapter xuyên context, thêm node app của context kia (`x.*`).
6. **Domain:** constructor kiểm tra input, method thay đổi trạng thái, công thức; ghi BR mà nó thực thi.
7. **SQL:** tên query sqlc trên nhãn cạnh repository → bảng; bảng là node `tbl.*` trỏ migration tạo nó.
8. **Nhánh rẽ:** mỗi `return` sớm có ý nghĩa nghiệp vụ → `error` hoặc `alt`. Đối chiếu mã lỗi với `errors.go` và ánh xạ mã lỗi sang HTTP status ở `internal/platform/problem`.
9. **Entity:** struct domain luồng tạo hoặc sửa; field kèm ý nghĩa nghiệp vụ, bất biến kèm BR.
10. **Kiểm tra lại:** mọi node xuất hiện ở ít nhất một cạnh; mọi BR được nhắc có trong `rules`; mô tả 1–2 câu tiếng Việt, nói vì sao chứ không chép code.

Không suy đoán: nếu không tìm thấy code cho một bước UC mô tả, để node `planned` và nói rõ trong báo cáo.
