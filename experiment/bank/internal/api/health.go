package api

import "net/http"

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.log.DebugContext(r.Context(), "health checked")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
