package domain

import "familyshop-hub/internal/kernel"

// Business errors. kernel.Error matches by code, so the two BR-07 errors are
// the same rule to errors.Is; they differ only in what they tell the user.
var (
	ErrStockTrackingNotAllowed = &kernel.Error{Code: "BR-07", Kind: kernel.ErrorKindInvalid,
		Message: "Cửa hàng này không theo dõi tồn kiểu này."}
	ErrStockTrackingImmutable = &kernel.Error{Code: "BR-07", Kind: kernel.ErrorKindConflict,
		Message: "Không đổi được kiểu theo dõi tồn của sản phẩm đã tạo."}
	ErrProductHasTransactions = &kernel.Error{Code: "BR-06", Kind: kernel.ErrorKindConflict,
		Message: "Sản phẩm đã có giao dịch, không xóa được. Hãy ngừng bán thay vì xóa."}
	ErrProductNotFound = &kernel.Error{Code: "PRODUCT_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy sản phẩm."}
	ErrCategoryNotFound = &kernel.Error{Code: "CATEGORY_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy nhóm sản phẩm."}
)

// Uniqueness is enforced by the database; the adapter turns a violation into
// one of these field errors so the form shows it next to the right field.
var (
	ErrNameTaken = kernel.NewValidationError(kernel.FieldError{
		Field: "name", Message: "Đã có sản phẩm đang bán cùng tên"})
	ErrSKUTaken = kernel.NewValidationError(kernel.FieldError{
		Field: "sku", Message: "Mã SKU đã dùng cho sản phẩm khác"})
	ErrCategoryNameTaken = kernel.NewValidationError(kernel.FieldError{
		Field: "name", Message: "Đã có nhóm cùng tên"})
)
