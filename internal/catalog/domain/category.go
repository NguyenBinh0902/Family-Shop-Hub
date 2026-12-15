package domain

// ParseCategoryName validates the name of a product category. Uniqueness in
// the store, case aside, is checked by the database (ErrCategoryNameTaken).
func ParseCategoryName(raw string) (string, error) {
	var f fieldErrors
	name := f.text("name", raw, 1, 120)
	return name, f.err()
}
