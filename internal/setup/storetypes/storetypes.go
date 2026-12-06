// Package storetypes loads the store type files embedded in the binary
// (store-types.md, ADR-0002). A broken file is a developer error: Load reports
// every problem of every file at once and the API refuses to start.
package storetypes

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/setup/domain"
)

// Files are the store type files of this build: <code>/v<version>.json.
//
//go:embed */*.json
var Files embed.FS

// Registry holds every loaded version of every store type.
type Registry struct {
	types  map[key]domain.StoreType
	latest map[string]int
}

type key struct {
	code    string
	version int
}

// Get returns one version of a store type.
func (r *Registry) Get(code string, version int) (domain.StoreType, bool) {
	t, ok := r.types[key{code, version}]
	return t, ok
}

// Latest returns the newest version of a store type, the one new stores use.
func (r *Registry) Latest(code string) (domain.StoreType, bool) {
	v, ok := r.latest[code]
	if !ok {
		return domain.StoreType{}, false
	}
	return r.Get(code, v)
}

// Available lists the newest version of every type offered for new stores,
// F&B first, then by code. Not by name: Go compares strings byte by byte, which
// puts "đ" after "x"; Vietnamese collation would need golang.org/x/text.
func (r *Registry) Available() []domain.StoreType {
	var out []domain.StoreType
	for code := range r.latest {
		if t, _ := r.Latest(code); t.Available {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b domain.StoreType) int {
		return cmp.Or(cmp.Compare(a.Group, b.Group), cmp.Compare(a.Code, b.Code))
	})
	return out
}

var (
	fileName  = regexp.MustCompile(`^([a-z]+\.[a-z_]+)/v([1-9][0-9]*)\.json$`)
	snakeCase = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	iconName  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Load reads and validates every store type file in fsys.
func Load(fsys fs.FS) (*Registry, error) {
	r := &Registry{types: map[key]domain.StoreType{}, latest: map[string]int{}}
	var errs []error
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		t, err := loadFile(fsys, p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
			return nil
		}
		r.types[key{t.Code, t.Version}] = t
		r.latest[t.Code] = max(r.latest[t.Code], t.Version)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read store types: %w", err)
	}
	if len(r.types) == 0 && len(errs) == 0 {
		errs = append(errs, errors.New("no store type files"))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("invalid store types:\n%w", err)
	}
	return r, nil
}

// file mirrors the JSON format. Unknown fields are rejected, so a typo in a
// field name fails instead of being silently ignored.
type file struct {
	Code         string   `json:"code"`
	Version      int      `json:"version"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Group        string   `json:"group"`
	Icon         string   `json:"icon"`
	Available    *bool    `json:"available"`
	Capabilities []string `json:"capabilities"`
	Defaults     struct {
		AllowNegativeStock *bool `json:"allowNegativeStock"`
	} `json:"defaults"`
	ProductAttributes []struct {
		Key        string   `json:"key"`
		Label      string   `json:"label"`
		Type       string   `json:"type"`
		Required   bool     `json:"required"`
		Options    []string `json:"options"`
		Deprecated bool     `json:"deprecated"`
	} `json:"productAttributes"`
	Seed struct {
		Categories   []string `json:"categories"`
		OptionGroups []struct {
			Name      string `json:"name"`
			Selection string `json:"selection"`
			Required  bool   `json:"required"`
			MaxSelect int    `json:"maxSelect"`
			Options   []struct {
				Name       string `json:"name"`
				PriceDelta int64  `json:"priceDelta"`
			} `json:"options"`
		} `json:"optionGroups"`
	} `json:"seed"`
}

func loadFile(fsys fs.FS, p string) (domain.StoreType, error) {
	m := fileName.FindStringSubmatch(p)
	if m == nil {
		return domain.StoreType{}, errors.New("file must be named <code>/v<version>.json")
	}
	raw, err := fs.ReadFile(fsys, p)
	if err != nil {
		return domain.StoreType{}, err
	}
	var f file
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return domain.StoreType{}, fmt.Errorf("decode: %w", err)
	}
	if dec.More() {
		return domain.StoreType{}, errors.New("decode: data after the JSON object")
	}

	var problems []string
	bad := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if f.Code != m[1] || fmt.Sprint(f.Version) != m[2] {
		bad("code %q and version %d do not match the file name %s", f.Code, f.Version, path.Clean(p))
	}
	if strings.TrimSpace(f.Name) == "" || strings.TrimSpace(f.Description) == "" {
		bad("name and description are required")
	}
	group := domain.StoreGroup(f.Group)
	if group != domain.GroupFNB && group != domain.GroupSerial {
		bad("group must be FNB or SERIAL, got %q", f.Group)
	}
	if !iconName.MatchString(f.Icon) {
		bad("icon must be a lucide icon name such as cup-soda, got %q", f.Icon)
	}
	if f.Available == nil {
		bad("available is required")
	}
	if f.Defaults.AllowNegativeStock == nil {
		bad("defaults.allowNegativeStock is required (BR-13)")
	}
	caps, capsErr := domain.NewCapabilitySet(f.Capabilities)
	if capsErr != nil {
		bad("%v", capsErr)
	}

	t := domain.StoreType{
		Code: f.Code, Version: f.Version, Name: f.Name, Description: f.Description,
		Group: group, Icon: f.Icon, Capabilities: caps,
	}
	if f.Available != nil {
		t.Available = *f.Available
	}
	if f.Defaults.AllowNegativeStock != nil {
		t.AllowNegativeStock = *f.Defaults.AllowNegativeStock
	}

	keys := map[string]bool{}
	for _, a := range f.ProductAttributes {
		where := fmt.Sprintf("attribute %q", a.Key)
		if !snakeCase.MatchString(a.Key) {
			bad("%s: key must be snake_case", where)
		}
		if keys[a.Key] {
			bad("%s: key used twice", where)
		}
		keys[a.Key] = true
		if strings.TrimSpace(a.Label) == "" {
			bad("%s: label is required", where)
		}
		typ := domain.AttributeType(a.Type)
		switch typ {
		case domain.AttrSelect, domain.AttrMultiselect:
			if len(a.Options) == 0 {
				bad("%s: %s needs options", where, a.Type)
			}
			if hasDuplicates(a.Options) {
				bad("%s: options repeat", where)
			}
		case domain.AttrText, domain.AttrNumber, domain.AttrDate:
			if len(a.Options) != 0 {
				bad("%s: only select and multiselect take options", where)
			}
		default:
			bad("%s: unknown type %q", where, a.Type)
		}
		t.ProductAttributes = append(t.ProductAttributes, domain.AttributeDef{
			Key: a.Key, Label: a.Label, Type: typ, Required: a.Required,
			Options: a.Options, Deprecated: a.Deprecated,
		})
	}

	for _, c := range f.Seed.Categories {
		if strings.TrimSpace(c) == "" {
			bad("seed: empty category name")
		}
	}
	if hasDuplicates(f.Seed.Categories) {
		bad("seed: category names repeat")
	}
	t.Seed.Categories = f.Seed.Categories

	// Skipped when the capabilities themselves are broken: the set is empty
	// then, and the message would point at the wrong problem.
	if capsErr == nil && len(f.Seed.OptionGroups) > 0 && !caps.Has(domain.FnbOptions) {
		bad("seed: option groups need capability %q", domain.FnbOptions)
	}
	var groupNames []string
	for _, g := range f.Seed.OptionGroups {
		where := fmt.Sprintf("seed option group %q", g.Name)
		groupNames = append(groupNames, g.Name)
		if strings.TrimSpace(g.Name) == "" || len(g.Options) == 0 {
			bad("%s: needs a name and options", where)
		}
		switch {
		case g.Selection != "SINGLE" && g.Selection != "MULTI":
			bad("%s: selection must be SINGLE or MULTI", where)
		case g.MaxSelect != 0 && (g.Selection != "MULTI" || g.MaxSelect < 1 || g.MaxSelect > len(g.Options)):
			bad("%s: maxSelect only for MULTI, between 1 and the number of options", where)
		}
		seed := domain.OptionGroupSeed{Name: g.Name, Selection: g.Selection, Required: g.Required, MaxSelect: g.MaxSelect}
		var optionNames []string
		for _, o := range g.Options {
			optionNames = append(optionNames, o.Name)
			if strings.TrimSpace(o.Name) == "" || o.PriceDelta < 0 {
				bad("%s: option needs a name and a price delta ≥ 0", where)
			}
			seed.Options = append(seed.Options, domain.OptionSeed{Name: o.Name, PriceDelta: kernel.Money(o.PriceDelta)})
		}
		if hasDuplicates(optionNames) {
			bad("%s: option names repeat", where)
		}
		t.Seed.OptionGroups = append(t.Seed.OptionGroups, seed)
	}
	if hasDuplicates(groupNames) {
		bad("seed: option group names repeat")
	}

	if problems != nil {
		return domain.StoreType{}, errors.New(strings.Join(problems, "; "))
	}
	return t, nil
}

func hasDuplicates(values []string) bool {
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		k := strings.ToLower(strings.TrimSpace(v))
		if seen[k] {
			return true
		}
		seen[k] = true
	}
	return false
}
