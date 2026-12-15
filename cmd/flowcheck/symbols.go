package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// decl is what the checker learns about a declaration.
type decl struct {
	line      int
	signature string            // functions only, whitespace collapsed
	fields    map[string]string // struct fields or table columns: name → type ("" for tables)
	code      string            // the Code of a *kernel.Error variable, if any
}

// resolver finds declarations, parsing each file once.
type resolver struct {
	root  string
	fset  *token.FileSet
	files map[string]*ast.File
}

func newResolver(root string) *resolver {
	return &resolver{root: root, fset: token.NewFileSet(), files: map[string]*ast.File{}}
}

// resolve finds symbol in file. The symbol forms are described in
// .claude/skills/flow-viz/references/schema.md.
func (r *resolver) resolve(symbol, file string) (decl, error) {
	switch {
	case strings.HasPrefix(symbol, "table:"):
		return r.table(strings.TrimPrefix(symbol, "table:"), file)
	case strings.HasPrefix(symbol, "query:"):
		return r.query(strings.TrimPrefix(symbol, "query:"), file)
	default:
		return r.goDecl(symbol, file)
	}
}

func (r *resolver) lines(file string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(r.root, file))
	if err != nil {
		return nil, fmt.Errorf("không đọc được %s", file)
	}
	return strings.Split(string(raw), "\n"), nil
}

var columnRE = regexp.MustCompile(`^\s+([a-z_][a-z0-9_]*)\s`)

// table finds CREATE TABLE name in a migration and lists its columns.
func (r *resolver) table(name, file string) (decl, error) {
	lines, err := r.lines(file)
	if err != nil {
		return decl{}, err
	}
	head := regexp.MustCompile(`(?i)^CREATE TABLE (IF NOT EXISTS )?` + regexp.QuoteMeta(name) + `\s*\(`)
	for i, l := range lines {
		if !head.MatchString(l) {
			continue
		}
		d := decl{line: i + 1, fields: map[string]string{}}
		for _, col := range lines[i+1:] {
			if strings.HasPrefix(col, ")") {
				break
			}
			if m := columnRE.FindStringSubmatch(col); m != nil {
				switch strings.ToUpper(m[1]) {
				case "CHECK", "UNIQUE", "FOREIGN", "PRIMARY", "CONSTRAINT", "WHEN", "ELSE", "END":
				default:
					d.fields[m[1]] = ""
				}
			}
		}
		return d, nil
	}
	return decl{}, fmt.Errorf("không có CREATE TABLE %s trong %s", name, file)
}

// query finds a sqlc query by name.
func (r *resolver) query(name, file string) (decl, error) {
	lines, err := r.lines(file)
	if err != nil {
		return decl{}, err
	}
	for i, l := range lines {
		if strings.HasPrefix(l, "-- name: "+name+" ") {
			return decl{line: i + 1}, nil
		}
	}
	return decl{}, fmt.Errorf("không có query %s trong %s", name, file)
}

func (r *resolver) parse(file string) (*ast.File, error) {
	if f, ok := r.files[file]; ok {
		return f, nil
	}
	f, err := parser.ParseFile(r.fset, filepath.Join(r.root, file), nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("không đọc được %s: %w", file, err)
	}
	r.files[file] = f
	return f, nil
}

// splitGoSymbol splits "internal/x/app.(*Service).Do" into the package
// directory, the receiver type ("" for none), whether the receiver is a
// pointer, and the name.
func splitGoSymbol(symbol string) (pkg, recv string, ptr bool, name string, err error) {
	slash := strings.LastIndex(symbol, "/")
	dot := strings.Index(symbol[slash+1:], ".")
	if dot < 0 {
		return "", "", false, "", fmt.Errorf("symbol %q thiếu tên sau package", symbol)
	}
	pkg, name = symbol[:slash+1+dot], symbol[slash+1+dot+1:]
	switch {
	case strings.HasPrefix(name, "(*"):
		end := strings.Index(name, ").")
		if end < 0 {
			return "", "", false, "", fmt.Errorf("symbol %q: receiver viết dạng (*T).Method", symbol)
		}
		return pkg, name[2:end], true, name[end+2:], nil
	case strings.Contains(name, "."):
		recv, name, _ = strings.Cut(name, ".")
		return pkg, recv, false, name, nil
	}
	return pkg, "", false, name, nil
}

func (r *resolver) goDecl(symbol, file string) (decl, error) {
	pkg, recv, ptr, name, err := splitGoSymbol(symbol)
	if err != nil {
		return decl{}, err
	}
	if dir := filepath.ToSlash(filepath.Dir(file)); dir != pkg {
		return decl{}, fmt.Errorf("file %s không thuộc package %s của symbol", file, pkg)
	}
	f, err := r.parse(file)
	if err != nil {
		return decl{}, err
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == name && receiverMatches(d, recv, ptr) {
				return decl{line: r.fset.Position(d.Pos()).Line, signature: r.signature(d)}, nil
			}
		case *ast.GenDecl:
			if recv != "" {
				continue
			}
			if found, ok := r.genDecl(d, name); ok {
				return found, nil
			}
		}
	}
	return decl{}, fmt.Errorf("không tìm thấy %s trong %s", symbol, file)
}

func receiverMatches(d *ast.FuncDecl, recv string, ptr bool) bool {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return recv == ""
	}
	t := d.Recv.List[0].Type
	star, isPtr := t.(*ast.StarExpr)
	if isPtr {
		t = star.X
	}
	id, ok := t.(*ast.Ident)
	return ok && recv != "" && id.Name == recv && isPtr == ptr
}

func (r *resolver) genDecl(d *ast.GenDecl, name string) (decl, bool) {
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if s.Name.Name != name {
				continue
			}
			found := decl{line: r.fset.Position(s.Name.Pos()).Line}
			if st, ok := s.Type.(*ast.StructType); ok {
				found.fields = map[string]string{}
				for _, fl := range st.Fields.List {
					typ := r.print(fl.Type)
					if len(fl.Names) == 0 { // embedded: named after its type
						found.fields[strings.TrimPrefix(typ[strings.LastIndex(typ, ".")+1:], "*")] = typ
					}
					for _, n := range fl.Names {
						found.fields[n.Name] = typ
					}
				}
			}
			return found, true
		case *ast.ValueSpec:
			for i, n := range s.Names {
				if n.Name != name {
					continue
				}
				found := decl{line: r.fset.Position(n.Pos()).Line}
				if i < len(s.Values) {
					found.code = errorCode(s.Values[i])
				}
				return found, true
			}
		}
	}
	return decl{}, false
}

// errorCode returns the Code of &kernel.Error{Code: "...", ...}, or "".
func errorCode(e ast.Expr) string {
	u, ok := e.(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return ""
	}
	lit, ok := u.X.(*ast.CompositeLit)
	if !ok {
		return ""
	}
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Code" {
			if v, ok := kv.Value.(*ast.BasicLit); ok && v.Kind == token.STRING {
				s, _ := strconv.Unquote(v.Value)
				return s
			}
		}
	}
	return ""
}

func (r *resolver) print(n any) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, r.fset, n); err != nil {
		return ""
	}
	return normalize(buf.String())
}

// signature prints a function's declaration without its body or comment.
func (r *resolver) signature(d *ast.FuncDecl) string {
	return r.print(&ast.FuncDecl{Recv: d.Recv, Name: d.Name, Type: d.Type})
}

var spaceRE = regexp.MustCompile(`\s+`)

// normalize collapses whitespace and the trailing comma of a parameter list
// split over lines, so a signature compares equal however it is wrapped.
func normalize(s string) string {
	s = spaceRE.ReplaceAllString(strings.TrimSpace(s), " ")
	s = strings.ReplaceAll(s, "( ", "(")
	return strings.ReplaceAll(s, ", )", ")")
}
