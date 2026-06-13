package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// paginationParams reads ?limit= and ?cursor= from the query string. limit==0
// signals to the store to use its default.
func paginationParams(r *http.Request) (limit int, cursor string) {
	cursor = r.URL.Query().Get("cursor")
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil {
			limit = n
		}
	}
	return limit, cursor
}

// decodeJSON parses the request body into v.
func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(v)
}

// previewText truncates a message to a short inbox preview.
func previewText(s string) string {
	const max = 80
	if len([]rune(s)) > max {
		return string([]rune(s)[:max]) + "…"
	}
	return s
}
