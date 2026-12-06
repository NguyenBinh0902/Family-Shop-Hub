package domain

import (
	"familyshop-hub/internal/kernel"
)

// StoreGroup is the family a store type belongs to.
type StoreGroup string

// Store groups of the MVP.
const (
	GroupFNB    StoreGroup = "FNB"
	GroupSerial StoreGroup = "SERIAL"
)

// AttributeType is the kind of a dynamic product attribute.
type AttributeType string

// Attribute types (store-types.md).
const (
	AttrText        AttributeType = "text"
	AttrNumber      AttributeType = "number"
	AttrSelect      AttributeType = "select"
	AttrMultiselect AttributeType = "multiselect"
	AttrDate        AttributeType = "date"
)

// AttributeDef declares a dynamic product field of a store type. Keys never
// change; a removed field is marked Deprecated so old data stays readable.
type AttributeDef struct {
	Key        string
	Label      string
	Type       AttributeType
	Required   bool
	Options    []string
	Deprecated bool
}

// OptionSeed is a sample option such as "L +6.000".
type OptionSeed struct {
	Name       string
	PriceDelta kernel.Money
}

// OptionGroupSeed is a sample option group such as "Size". Stored once option
// groups exist (M7).
type OptionGroupSeed struct {
	Name      string
	Selection string // SINGLE or MULTI
	Required  bool
	MaxSelect int // 0: no limit; only for MULTI
	Options   []OptionSeed
}

// Seed is the sample data loaded once, when a store is created.
type Seed struct {
	Categories   []string
	OptionGroups []OptionGroupSeed
}

// StoreType is one version of a store type (ADR-0002). Versions in use are
// never edited; breaking changes add a version.
type StoreType struct {
	Code               string
	Version            int
	Name               string
	Description        string
	Group              StoreGroup
	Icon               string // lucide icon name
	Available          bool   // false hides it from store creation
	Capabilities       CapabilitySet
	AllowNegativeStock bool // default for new stores (BR-13)
	ProductAttributes  []AttributeDef
	Seed               Seed
}
