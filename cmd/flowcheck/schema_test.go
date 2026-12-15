package main

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestSchemaMatchesStructs keeps docs/flows/flow.schema.json, which editors
// use, in step with the structs the checker decodes.
func TestSchemaMatchesStructs(t *testing.T) {
	raw, err := os.ReadFile("../../docs/flows/flow.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type object struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	var schema struct {
		object
		Defs map[string]object `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	types := map[string]reflect.Type{
		"": reflect.TypeFor[Flow](), "meta": reflect.TypeFor[Meta](), "entrypoint": reflect.TypeFor[Entrypoint](),
		"node": reflect.TypeFor[Node](), "edge": reflect.TypeFor[Edge](), "group": reflect.TypeFor[Group](),
		"entity": reflect.TypeFor[Entity](), "field": reflect.TypeFor[Field](), "invariant": reflect.TypeFor[Invariant](),
		"relation": reflect.TypeFor[Relation](), "state": reflect.TypeFor[State](), "error": reflect.TypeFor[FlowError](),
		"rule": reflect.TypeFor[Rule](),
	}
	if len(schema.Defs)+1 != len(types) {
		t.Errorf("schema has %d definitions, structs %d", len(schema.Defs)+1, len(types))
	}
	for def, typ := range types {
		obj := schema.object
		if def != "" {
			obj = schema.Defs[def]
		}
		var inSchema []string
		for k := range obj.Properties {
			inSchema = append(inSchema, k)
		}
		slices.Sort(inSchema)
		if got := jsonNames(typ); !slices.Equal(got, inSchema) {
			t.Errorf("%q: struct %v, schema %v", def, got, inSchema)
		}
	}
}

// jsonNames lists the JSON names of a struct, embedded fields included.
func jsonNames(t reflect.Type) []string {
	var out []string
	for _, f := range reflect.VisibleFields(t) {
		if f.Anonymous {
			continue
		}
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
