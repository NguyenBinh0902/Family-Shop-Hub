package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// Flow is one docs/flows/<slug>.flow.json: the business flow of one
// feature, traced from the code (see .claude/skills/flow-viz).
type Flow struct {
	Schema        string      `json:"$schema,omitempty"`
	SchemaVersion int         `json:"schemaVersion"`
	Meta          Meta        `json:"meta"`
	Nodes         []Node      `json:"nodes"`
	Edges         []Edge      `json:"edges"`
	Groups        []Group     `json:"groups,omitempty"`
	Entities      []Entity    `json:"entities,omitempty"`
	States        []State     `json:"states,omitempty"`
	Errors        []FlowError `json:"errors,omitempty"`
	Rules         []Rule      `json:"rules,omitempty"`
}

// Meta describes the flow as a whole.
type Meta struct {
	Slug       string     `json:"slug"`
	Name       string     `json:"name"`
	Summary    string     `json:"summary"`
	Entrypoint Entrypoint `json:"entrypoint"`
	UseCases   []string   `json:"useCases"`
	Contexts   []string   `json:"contexts"`
	Status     string     `json:"status"`
	UpdatedAt  string     `json:"updatedAt"`
	Commit     string     `json:"commit,omitempty"`
}

// Entrypoint is the API operation that starts the flow.
type Entrypoint struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	OperationID string `json:"operationId"`
}

// CodeRef points at a declaration. Symbol is the source of truth; Line is
// where it was last seen, which -fix keeps up to date.
type CodeRef struct {
	Symbol string `json:"symbol,omitempty"`
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
}

// Node is one participant of the flow.
type Node struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Layer   string `json:"layer,omitempty"`
	Context string `json:"context,omitempty"`
	Label   string `json:"label"`
	CodeRef
	Signature   string   `json:"signature,omitempty"`
	Description string   `json:"description"`
	Rules       []string `json:"rules,omitempty"`
	Status      string   `json:"status"`
}

// Edge is one step: a call, a write or a returned error.
type Edge struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	Label     string `json:"label"`
	Order     int    `json:"order"`
	Path      string `json:"path"`
	Condition string `json:"condition,omitempty"`
	Group     string `json:"group,omitempty"`
}

// Group frames edges, such as those of one transaction.
type Group struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Entity is a domain type or table the flow reads or writes.
type Entity struct {
	Name string `json:"name"`
	CodeRef
	Description string      `json:"description,omitempty"`
	Fields      []Field     `json:"fields,omitempty"`
	Invariants  []Invariant `json:"invariants,omitempty"`
	Relations   []Relation  `json:"relations,omitempty"`
}

// Field is a field of an entity.
type Field struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Meaning string `json:"meaning"`
}

// Invariant is a rule an entity always keeps.
type Invariant struct {
	Text string `json:"text"`
	Rule string `json:"rule,omitempty"`
}

// Relation links two entities.
type Relation struct {
	To    string `json:"to"`
	Kind  string `json:"kind"`
	Label string `json:"label,omitempty"`
}

// State is one transition of a state machine.
type State struct {
	Entity  string `json:"entity"`
	From    string `json:"from"`
	To      string `json:"to"`
	Trigger string `json:"trigger"`
	Guard   string `json:"guard,omitempty"`
	CodeRef
}

// FlowError is an error the flow can end with.
type FlowError struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Status    int    `json:"status"`
	Title     string `json:"title"`
	Condition string `json:"condition"`
	Node      string `json:"node"`
	CodeRef
}

// Rule is a business rule the flow relies on.
type Rule struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	CodeRef
}

// readFlow decodes a flow strictly: an unknown field is an error, so a typo
// cannot silently drop data.
func readFlow(path string) (Flow, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Flow{}, nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var f Flow
	if err := dec.Decode(&f); err != nil {
		return Flow{}, raw, fmt.Errorf("JSON không đúng schema: %w", err)
	}
	return f, raw, nil
}

// canonical encodes v the way every generated file is written: two-space
// indent, UTF-8 kept as is, a final newline.
func canonical(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
