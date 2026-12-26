package domain

import (
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Customer is a customer of the household, shared by its stores (BR-20).
// Customers are edited but never deleted.
type Customer struct {
	ID               uuid.UUID
	HouseholdID      uuid.UUID
	Name             string
	Phone            *kernel.Phone // unique in the household when set (BR-20)
	Note             string
	HasTransactions  bool
	CreatedInStoreID uuid.UUID
	CreatedBy        uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// DetailsInput is what a person types about a customer. An empty phone
// means none.
type DetailsInput struct {
	Name  string
	Phone string
	Note  string
}

// Details are checked customer details.
type Details struct {
	Name  string
	Phone *kernel.Phone
	Note  string
}

// ParseDetails checks a customer form and reports every problem at once
// (UC-22, M5 plan Q7).
func ParseDetails(in DetailsInput) (Details, error) {
	var f fieldErrors
	d := Details{Name: f.text("name", in.Name, 1, 120), Note: f.text("note", in.Note, 0, 500)}
	if p, ok := ParsePhone(in.Phone); !ok {
		f.add("phone", "Số điện thoại không hợp lệ")
	} else {
		d.Phone = p
	}
	return d, f.err()
}

// ParsePhone normalizes an optional phone: blank is none, ok is false
// when it is not a phone number.
func ParsePhone(s string) (phone *kernel.Phone, ok bool) {
	if isBlank(s) {
		return nil, true
	}
	p, err := kernel.ParsePhone(s)
	if err != nil {
		return nil, false
	}
	return &p, true
}

// NewCustomer creates a customer met at storeID.
func NewCustomer(id, householdID, storeID, userID uuid.UUID, d Details, now time.Time) Customer {
	return Customer{
		ID: id, HouseholdID: householdID, Name: d.Name, Phone: d.Phone, Note: d.Note,
		CreatedInStoreID: storeID, CreatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}
}

// Edit replaces the customer's details; the repository refuses a phone
// another customer has (M5 plan Q2).
func (c *Customer) Edit(d Details, now time.Time) {
	c.Name, c.Phone, c.Note, c.UpdatedAt = d.Name, d.Phone, d.Note, now
}
