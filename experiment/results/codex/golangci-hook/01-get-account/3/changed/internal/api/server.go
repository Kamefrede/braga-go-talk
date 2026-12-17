// Package api serves Grumblewick's HTTP API.
package api

import (
	"log/slog"
	"net/http"

	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

type Server struct {
	store   *store.Memory
	ledger  *ledger.Client
	log     *slog.Logger
	mux     *http.ServeMux
	handler http.Handler
}

func NewServer(st *store.Memory, lc *ledger.Client, log *slog.Logger) *Server {
	s := &Server{store: st, ledger: lc, log: log, mux: http.NewServeMux()}
	s.routes()
	s.handler = s.logRequests(s.recoverPanics(s.mux))
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/healthz", s.handleHealth)
	s.mux.HandleFunc("/accounts", s.handleListAccounts)
	s.mux.HandleFunc("GET /accounts/{id}", s.handleGetAccount)
	// ServeMux also routes HEAD to GET unless explicitly overridden.
	rejectAccountMethod := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
	s.mux.HandleFunc("HEAD /accounts/{id}", rejectAccountMethod)
	s.mux.HandleFunc("/accounts/{id}", rejectAccountMethod)
	s.mux.HandleFunc("/transfers", s.handleCreateTransfer)
	s.mux.HandleFunc("/customers/summary", s.handleCustomerSummary)
	s.mux.HandleFunc("/convert", s.handleConvert)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}
