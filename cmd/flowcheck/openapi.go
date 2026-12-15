package main

import (
	"fmt"
	"strings"
)

// apiPrefix is where the router mounts api/openapi.yaml.
const apiPrefix = "/api/v1"

// findOperation looks for path, method and operationId in api/openapi.yaml.
// The spec is written in a regular style (paths indented two spaces,
// methods four), so a line scan is enough and needs no YAML library.
func (r *resolver) findOperation(ep Entrypoint) (int, error) {
	lines, err := r.lines("api/openapi.yaml")
	if err != nil {
		return 0, err
	}
	path, ok := strings.CutPrefix(ep.Path, apiPrefix)
	if !ok {
		return 0, fmt.Errorf("path %s phải bắt đầu bằng %s", ep.Path, apiPrefix)
	}
	start := -1
	for i, l := range lines {
		if l == "  "+path+":" {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, fmt.Errorf("api/openapi.yaml không có path %s", path)
	}
	method := "    " + strings.ToLower(ep.Method) + ":"
	for i := start + 1; i < len(lines) && !strings.HasPrefix(lines[i], "  /") && !isTopLevel(lines[i]); i++ {
		if lines[i] != method {
			continue
		}
		for j := i + 1; j < len(lines) && strings.HasPrefix(lines[j], "      "); j++ {
			if id, ok := strings.CutPrefix(strings.TrimSpace(lines[j]), "operationId:"); ok {
				if got := strings.TrimSpace(id); got != ep.OperationID {
					return 0, fmt.Errorf("operationId của %s %s là %s, flow ghi %s", ep.Method, path, got, ep.OperationID)
				}
				return i + 1, nil
			}
		}
		return 0, fmt.Errorf("%s %s không có operationId", ep.Method, path)
	}
	return 0, fmt.Errorf("api/openapi.yaml không có %s %s", ep.Method, path)
}

func isTopLevel(l string) bool { return l != "" && l[0] != ' ' && l[0] != '#' }
