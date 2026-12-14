package domain

// PaymentMethod is how a supplier was paid. The zero value is invalid.
type PaymentMethod int

// Payment methods.
const (
	PaymentUnknown PaymentMethod = iota
	PaymentCash
	PaymentBankTransfer
	PaymentEWallet
)
