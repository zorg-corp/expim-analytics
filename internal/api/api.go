package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/shared/apperr"
)

type HealthChecker interface {
	Check(ctx context.Context) error
}

type healthResponse struct {
	Status string `json:"status"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details"`
}

type errorResponse struct {
	Error errorPayload `json:"error"`
}

type Dependencies struct {
	Health   HealthChecker
	Static   http.Handler
	Reports  Reports
	Commands Commands
}

type server struct {
	health   HealthChecker
	static   http.Handler
	reports  Reports
	commands Commands
}

func New(deps Dependencies) http.Handler {
	s := &server{
		health:   deps.Health,
		static:   deps.Static,
		reports:  deps.Reports,
		commands: deps.Commands,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("/api/health", s.handleMethodNotAllowed)
	mux.HandleFunc("GET /api/products", s.handleProducts)
	mux.HandleFunc("/api/products", s.handleMethodNotAllowed)
	mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	mux.HandleFunc("/api/dashboard", s.handleMethodNotAllowed)
	mux.HandleFunc("GET /api/inventory", s.handleInventory)
	mux.HandleFunc("/api/inventory", s.handleMethodNotAllowed)
	mux.HandleFunc("GET /api/purchases", s.handlePurchases)
	mux.HandleFunc("POST /api/purchases", s.handleCreatePurchase)
	mux.HandleFunc("/api/purchases", s.handleMethodNotAllowed)
	mux.HandleFunc("GET /api/sales", s.handleSales)
	mux.HandleFunc("POST /api/sales", s.handleCreateSale)
	mux.HandleFunc("/api/sales", s.handleMethodNotAllowed)
	mux.HandleFunc("/api/", s.handleNotFound)
	mux.HandleFunc("/", s.handleStatic)
	return mux
}

func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.health.Check(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, apperr.Internal(err))
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (s *server) handleMethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusMethodNotAllowed, apperr.New(apperr.CodeMethodNotAllowed, "method not allowed", nil))
}

func (s *server) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, apperr.NotFound("resource not found"))
}

func (s *server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.static == nil {
		writeError(w, http.StatusNotFound, apperr.NotFound("resource not found"))
		return
	}
	s.static.ServeHTTP(w, r)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return apperr.Validation("invalid request body", map[string]any{"reason": err.Error()})
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperr.Validation("invalid request body", map[string]any{"reason": "unexpected trailing data"})
	}
	return nil
}

func respondError(w http.ResponseWriter, err error) {
	var stock *analytics.InsufficientStockError
	if errors.As(err, &stock) {
		payload := apperr.New(apperr.CodeInsufficientStock, "insufficient stock", map[string]any{
			"product_id":    stock.ProductID,
			"requested_qty": stock.Requested,
			"available_qty": stock.Available,
		})
		writeError(w, http.StatusUnprocessableEntity, payload)
		return
	}
	writeError(w, statusForError(err), err)
}

func statusForError(err error) int {
	var typed *apperr.Error
	if errors.As(err, &typed) {
		switch typed.Code {
		case apperr.CodeValidation, apperr.CodeInsufficientStock:
			return http.StatusUnprocessableEntity
		case apperr.CodeNotFound:
			return http.StatusNotFound
		case apperr.CodeMethodNotAllowed:
			return http.StatusMethodNotAllowed
		default:
			return http.StatusInternalServerError
		}
	}
	return http.StatusInternalServerError
}

func writeError(w http.ResponseWriter, status int, err error) {
	payload := errorPayload{
		Code:    string(apperr.CodeInternal),
		Message: http.StatusText(status),
		Details: map[string]any{},
	}
	var typed *apperr.Error
	if errors.As(err, &typed) {
		payload.Code = string(typed.Code)
		payload.Message = typed.Message
		if typed.Details != nil {
			payload.Details = typed.Details
		}
	}
	writeJSON(w, status, errorResponse{Error: payload})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
