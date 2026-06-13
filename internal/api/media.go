package api

import "net/http"

const maxMediaBytes = 10 << 20 // 10 MB

// uploadMedia accepts a multipart/form-data POST with field "file" and writes
// it to Cloud Storage, returning the public URL.
func (s *Server) uploadMedia(w http.ResponseWriter, r *http.Request) {
	tid := tenantOf(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxMediaBytes)
	if err := r.ParseMultipartForm(maxMediaBytes); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Failed to parse multipart body")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Missing 'file' form field")
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	url, err := s.media.Upload(r.Context(), tid, header.Filename, contentType, file)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}
