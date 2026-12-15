package domain

type Error struct{ Code, Message string }

// ErrTaken is returned for a duplicate name.
var ErrTaken = &Error{Code: "NAME_TAKEN", Message: "x"}

// Item is a thing on sale.
type Item struct {
	ID    string
	Name  string
	Price int64
}

// Rename changes the name.
func (i *Item) Rename(name string) error {
	i.Name = name
	return nil
}
