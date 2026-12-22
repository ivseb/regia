package shared

import (
	"net/http"
	"strings"
)

// supplierWorkPath dice se il percorso è una rotta del lavoro del portale, con il metodo ammesso.
func supplierWorkPath(method, path string) bool {
	const base = "/api/v1/supplier-portal/work"
	rest, ok := strings.CutPrefix(path, base)
	if !ok {
		return false
	}
	if rest == "" {
		return method == http.MethodGet || method == http.MethodPost
	}
	ref, action, hasAction := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
	if !strings.HasPrefix(rest, "/") || ref == "" {
		return false
	}
	switch {
	case !hasAction:
		return method == http.MethodGet || method == http.MethodPatch
	case action == "transition":
		return method == http.MethodPost
	}
	return false
}
