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
	ErrOptionGroupNotFound = &kernel.Error{Code: "OPTION_GROUP_NOT_FOUND", Kind: kernel.ErrorKindNotFound,
		Message: "Không tìm thấy nhóm tùy chọn."}
	// ErrRecipeNotAllowed: only a product without stock of its own has a
	// recipe (M7 plan Q7).
	ErrRecipeNotAllowed = &kernel.Error{Code: "RECIPE_NOT_ALLOWED", Kind: kernel.ErrorKindInvalid,
		Message: "Chỉ món không theo dõi tồn mới có công thức."}
	// ErrProductInOpenOrder: a product on an open order of a table is not
	// deleted until the order is paid or deleted (UC-17).
	ErrProductInOpenOrder = &kernel.Error{Code: "PRODUCT_IN_OPEN_ORDER", Kind: kernel.ErrorKindConflict,
		Message: "Sản phẩm đang có trong đơn mở theo bàn, chưa xóa được. Hãy ngừng bán thay vì xóa."}
	// ErrProductIsIngredient: a recipe or an option takes the product from
	// stock, so it stays (M7 plan Q7).
	ErrProductIsIngredient = &kernel.Error{Code: "PRODUCT_IS_INGREDIENT", Kind: kernel.ErrorKindConflict,
		Message: "Sản phẩm đang là nguyên liệu của công thức hoặc tùy chọn, không xóa được."}
	ErrNoOptions = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không có tùy chọn món."}
	ErrNoRecipes = &kernel.Error{Code: "CAPABILITY_MISSING", Kind: kernel.ErrorKindNotFound,
		Message: "Cửa hàng này không dùng công thức."}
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
	ErrOptionGroupNameTaken = kernel.NewValidationError(kernel.FieldError{
		Field: "name", Message: "Đã có nhóm tùy chọn cùng tên"})
)
