package api

import (
	"encoding/json"
	"net/http"
)

// writeJSON encodes v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes the API contract's standard error envelope.
//
//	{ "error": { "code": "<errCode>", "message": "<message>" } }
func writeError(w http.ResponseWriter, status int, errCode, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": errCode, "message": message},
	})
}
