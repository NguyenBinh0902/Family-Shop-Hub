package main

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Values of the enumerated fields; flow.schema.json lists the same.
const (
	statusPlanned     = "planned"
	statusImplemented = "implemented"
	statusPartial     = "partial"
)

var (
	nodeKinds = []string{"actor", "handler", "usecase", "port", "adapter", "domain-service", "entity", "repository",
		"db-table", "external"}
	layers        = []string{"adapter-in", "application", "domain", "adapter-out"}
	edgePaths     = []string{"happy", "error", "alt"}
	relationKinds = []string{"1-1", "1-n", "n-1", "n-n"}
	methods       = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
	slugRE        = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// Report collects what the check found. Errors fail the check; warnings
// only inform.
type Report struct {
	Errors, Warnings []string
	Flows            int
}

// flowCheck checks one flow. With fix set it moves stale lines to where
// their symbol now is instead of reporting them.
type flowCheck struct {
	rp   *Report
	file string
	f    *Flow
	res  *resolver
	fix  bool
}

func (c *flowCheck) errorf(where, format string, args ...any) {
	c.rp.Errors = append(c.rp.Errors, fmt.Sprintf("%s: %s: %s", c.file, where, fmt.Sprintf(format, args...)))
}

func (c *flowCheck) warnf(where, format string, args ...any) {
	c.rp.Warnings = append(c.rp.Warnings, fmt.Sprintf("%s: %s: %s", c.file, where, fmt.Sprintf(format, args...)))
}

func (c *flowCheck) oneOf(where, field, v string, allowed []string) {
	if !slices.Contains(allowed, v) {
		c.errorf(where, "%s %q không hợp lệ, phải là một trong %s", field, v, strings.Join(allowed, ", "))
	}
}

func (c *flowCheck) required(where string, fields map[string]string) {
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if strings.TrimSpace(fields[name]) == "" {
			c.errorf(where, "thiếu %s", name)
		}
	}
}

// unique reports a repeated id; it returns the set of ids.
func (c *flowCheck) unique(what string, ids []string) map[string]bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			c.errorf(what, "id %q bị trùng", id)
		}
		seen[id] = true
	}
	return seen
}

// code checks a reference to a declaration. In a planned flow the code may
// not exist yet. required means an implemented flow must give one.
func (c *flowCheck) code(where string, ref *CodeRef, required bool) (decl, bool) {
	planned := c.f.Meta.Status == statusPlanned
	switch {
	case ref.Symbol == "" && ref.File == "":
		if required && !planned {
			c.errorf(where, "thiếu symbol và file")
		}
		return decl{}, false
	case ref.Symbol == "" || ref.File == "":
		if !planned {
			c.errorf(where, "cần cả symbol và file")
		}
		return decl{}, false
	}
	d, err := c.res.resolve(ref.Symbol, ref.File)
	if err != nil {
		if !planned {
			c.errorf(where, "%v → code đã đổi, chạy /flow-viz sync", err)
		}
		return decl{}, false
	}
	if ref.Line != d.line {
		if c.fix {
			ref.Line = d.line
		} else {
			c.errorf(where, "%s đang ở dòng %d, flow ghi %d → make flows-fix", ref.Symbol, d.line, ref.Line)
		}
	}
	return d, true
}

func (c *flowCheck) check() {
	f := c.f
	slug := strings.TrimSuffix(filepath.Base(c.file), ".flow.json")
	if f.SchemaVersion != 1 {
		c.errorf("schemaVersion", "phải là 1")
	}
	m := f.Meta
	if m.Slug != slug || !slugRE.MatchString(m.Slug) {
		c.errorf("meta.slug", "%q phải trùng tên file (%s) và chỉ gồm a-z, 0-9, -", m.Slug, slug)
	}
	c.required("meta", map[string]string{"name": m.Name, "summary": m.Summary, "entrypoint.path": m.Entrypoint.Path,
		"entrypoint.operationId": m.Entrypoint.OperationID})
	c.oneOf("meta.entrypoint", "method", m.Entrypoint.Method, methods)
	if _, err := time.Parse(time.DateOnly, m.UpdatedAt); err != nil {
		c.errorf("meta.updatedAt", "%q phải có dạng YYYY-MM-DD", m.UpdatedAt)
	}
	if len(m.UseCases) == 0 {
		c.errorf("meta.useCases", "cần ít nhất một UC")
	}
	if want := derivedStatus(f.Nodes); m.Status != want {
		c.errorf("meta.status", "là %q nhưng theo các node phải là %q", m.Status, want)
	}
	if _, err := c.res.findOperation(m.Entrypoint); err != nil {
		if m.Status == statusPlanned {
			c.warnf("meta.entrypoint", "%v (luồng còn planned)", err)
		} else {
			c.errorf("meta.entrypoint", "%v", err)
		}
	}
	nodes := c.checkNodes()
	c.checkEdges(nodes)
	c.checkEntities()
	for i := range f.States {
		s := &f.States[i]
		where := fmt.Sprintf("states[%d]", i)
		c.required(where, map[string]string{"entity": s.Entity, "from": s.From, "to": s.To, "trigger": s.Trigger})
		c.code(where, &s.CodeRef, false)
	}
	c.checkErrors(nodes)
	for i := range f.Rules {
		r := &f.Rules[i]
		where := fmt.Sprintf("rules[%d] %q", i, r.ID)
		c.required(where, map[string]string{"id": r.ID, "text": r.Text})
		c.code(where, &r.CodeRef, false)
	}
}

func derivedStatus(nodes []Node) string {
	planned := 0
	for _, n := range nodes {
		if n.Status == statusPlanned {
			planned++
		}
	}
	switch planned {
	case 0:
		return statusImplemented
	case len(nodes):
		return statusPlanned
	}
	return statusPartial
}

// codeless kinds stand outside the code: the user, another system.
func codeless(kind string) bool { return kind == "actor" || kind == "external" }

func (c *flowCheck) checkNodes() map[string]bool {
	ids := make([]string, 0, len(c.f.Nodes))
	for _, n := range c.f.Nodes {
		ids = append(ids, n.ID)
	}
	set := c.unique("nodes", ids)
	if len(c.f.Nodes) == 0 {
		c.errorf("nodes", "luồng cần ít nhất một node")
	}
	for i := range c.f.Nodes {
		n := &c.f.Nodes[i]
		where := fmt.Sprintf("nodes[%d] %q", i, n.Label)
		c.required(where, map[string]string{"id": n.ID, "label": n.Label, "description": n.Description})
		c.oneOf(where, "kind", n.Kind, nodeKinds)
		c.oneOf(where, "status", n.Status, []string{statusPlanned, statusImplemented})
		if codeless(n.Kind) {
			if n.Layer != "" {
				c.errorf(where, "%s không thuộc layer nào, bỏ trường layer", n.Kind)
			}
			continue
		}
		c.oneOf(where, "layer", n.Layer, layers)
		if n.Status == statusPlanned {
			if n.Symbol != "" && n.File != "" {
				if _, err := c.res.resolve(n.Symbol, n.File); err == nil {
					c.warnf(where, "%s đã có trong code, hãy chạy /flow-viz sync", n.Symbol)
				}
			}
			continue
		}
		d, ok := c.code(where, &n.CodeRef, true)
		if !ok || d.signature == "" {
			continue
		}
		switch {
		case n.Signature == "":
			c.errorf(where, "thiếu signature, trong code là: %s", d.signature)
		case normalize(n.Signature) != d.signature:
			c.errorf(where, "signature đã đổi\n  flow: %s\n  code: %s\n  → chạy /flow-viz sync", n.Signature, d.signature)
		}
	}
	return set
}

func (c *flowCheck) checkEdges(nodes map[string]bool) {
	ids := make([]string, 0, len(c.f.Edges))
	for _, e := range c.f.Edges {
		ids = append(ids, e.ID)
	}
	c.unique("edges", ids)
	groups := make([]string, 0, len(c.f.Groups))
	for _, g := range c.f.Groups {
		groups = append(groups, g.ID)
	}
	groupSet := c.unique("groups", groups)
	for i, e := range c.f.Edges {
		where := fmt.Sprintf("edges[%d] %q", i, e.ID)
		c.required(where, map[string]string{"id": e.ID, "label": e.Label})
		for _, end := range []string{e.From, e.To} {
			if !nodes[end] {
				c.errorf(where, "trỏ tới node %q không có", end)
			}
		}
		if e.Order < 1 {
			c.errorf(where, "order phải ≥ 1")
		}
		c.oneOf(where, "path", e.Path, edgePaths)
		if e.Path != "happy" && e.Condition == "" {
			c.errorf(where, "nhánh %s cần condition", e.Path)
		}
		if e.Group != "" && !groupSet[e.Group] {
			c.errorf(where, "group %q không có", e.Group)
		}
	}
}

func (c *flowCheck) checkEntities() {
	names := make([]string, 0, len(c.f.Entities))
	for _, e := range c.f.Entities {
		names = append(names, e.Name)
	}
	set := c.unique("entities", names)
	for i := range c.f.Entities {
		e := &c.f.Entities[i]
		where := fmt.Sprintf("entities[%d] %q", i, e.Name)
		d, ok := c.code(where, &e.CodeRef, true)
		for _, fl := range e.Fields {
			if fl.Name == "" || fl.Meaning == "" {
				c.errorf(where, "field cần name và meaning")
			}
			if !ok {
				continue
			}
			if d.fields == nil {
				c.errorf(where, "%s không phải struct hay bảng, không có field", e.Symbol)
				break
			}
			got, has := d.fields[fl.Name]
			switch {
			case !has:
				c.errorf(where, "field %s không còn trong %s → chạy /flow-viz sync", fl.Name, e.Symbol)
			case fl.Type != "" && got != "" && normalize(fl.Type) != got:
				c.errorf(where, "field %s có kiểu %s, flow ghi %s", fl.Name, got, fl.Type)
			}
		}
		for _, r := range e.Relations {
			if !set[r.To] {
				c.errorf(where, "quan hệ tới entity %q không có trong flow", r.To)
			}
			c.oneOf(where, "relation kind", r.Kind, relationKinds)
		}
		for _, inv := range e.Invariants {
			if inv.Text == "" {
				c.errorf(where, "invariant cần text")
			}
		}
	}
}

func (c *flowCheck) checkErrors(nodes map[string]bool) {
	ids := make([]string, 0, len(c.f.Errors))
	for _, e := range c.f.Errors {
		ids = append(ids, e.ID)
	}
	c.unique("errors", ids)
	for i := range c.f.Errors {
		e := &c.f.Errors[i]
		where := fmt.Sprintf("errors[%d] %q", i, e.ID)
		c.required(where, map[string]string{"id": e.ID, "code": e.Code, "title": e.Title, "condition": e.Condition})
		if !nodes[e.Node] {
			c.errorf(where, "node %q không có", e.Node)
		}
		if e.Status < 400 || e.Status > 599 {
			c.errorf(where, "status HTTP %d phải từ 400 đến 599", e.Status)
		}
		if d, ok := c.code(where, &e.CodeRef, false); ok && d.code != "" && d.code != e.Code {
			c.errorf(where, "%s có mã %s, flow ghi %s", e.Symbol, d.code, e.Code)
		}
	}
}

// Run checks every flow under root/docs/flows and the index. With fix it
// rewrites stale lines, the canonical formatting and the index.
func Run(root string, fix bool) (Report, error) {
	dir := filepath.Join(root, "docs", "flows")
	paths, err := filepath.Glob(filepath.Join(dir, "*.flow.json"))
	if err != nil {
		return Report{}, err
	}
	slices.Sort(paths)
	var rp Report
	res := newResolver(root)
	idx := Index{Flows: []IndexEntry{}}
	for _, path := range paths {
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		f, raw, err := readFlow(path)
		if err != nil {
			rp.Errors = append(rp.Errors, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		rp.Flows++
		(&flowCheck{rp: &rp, file: rel, f: &f, res: res, fix: fix}).check()
		out, err := canonical(f)
		if err != nil {
			return rp, err
		}
		switch {
		case bytes.Equal(out, raw):
		case fix:
			if err := os.WriteFile(path, out, 0o644); err != nil {
				return rp, err
			}
		default:
			rp.Errors = append(rp.Errors, rel+": chưa ở định dạng chuẩn (thụt 2 dấu cách, thứ tự trường theo schema) → make flows-fix")
		}
		idx.Flows = append(idx.Flows, indexEntry(f))
	}
	return rp, checkIndex(&rp, filepath.Join(dir, "index.json"), idx, fix)
}

func checkIndex(rp *Report, path string, idx Index, fix bool) error {
	want, err := canonical(idx)
	if err != nil {
		return err
	}
	got, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if bytes.Equal(got, want) {
		return nil
	}
	if fix {
		return os.WriteFile(path, want, 0o644)
	}
	rp.Errors = append(rp.Errors, "docs/flows/index.json: chưa khớp các flow → make flows-fix")
	return nil
}
