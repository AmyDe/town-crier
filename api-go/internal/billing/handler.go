package billing

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/httputil"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

const (
	maxRequestBytes = 4 << 10
	maxWebhookBytes = 1 << 20
)

type handler struct {
	svc           *Service
	logger        *slog.Logger
	playAvailable bool
}

// RouteOption configures Routes.
type RouteOption func(*handler)

// WithPlayAvailable sets playAvailable on the billing status, which says whether
// Google Play purchases can be verified.
func WithPlayAvailable(available bool) RouteOption {
	return func(h *handler) { h.playAvailable = available }
}

// Routes registers the billing routes. A nil Service means billing is off:
// checkout, portal and the webhook answer 503 billing_unavailable, and status
// answers available=false. The webhook is anonymous, authenticated by its
// Stripe signature.
//
//	POST /v1/billing/checkout  {"plan":"pro_monthly"} -> {"url":"https://..."}
//	POST /v1/billing/portal    -> {"url":"https://..."}
//	GET  /v1/billing/status    -> {"available":true,"lastCheckoutOutcome":null,"trialAvailable":true}
//	POST /v1/webhooks/stripe
//
// Status also carries "playAvailable":true when WithPlayAvailable(true) is
// given, whether or not web billing is on. The field is absent otherwise.
//
// While a plan change waits for the end of the paid period, status also carries
// "scheduledChange":{"plan":"personal_monthly","startsAt":"<RFC 3339>"}.
//
// Errors are {"error","code","message"}: 400 invalid_plan, 404
// no_billing_account or user_not_found, and 409 already_subscribed, which also
// carries "source".
func Routes(mux *http.ServeMux, svc *Service, logger *slog.Logger, opts ...RouteOption) {
	h := &handler{svc: svc, logger: logger}
	for _, opt := range opts {
		opt(h)
	}
	mux.HandleFunc("POST /v1/billing/checkout", h.available(h.checkout))
	mux.HandleFunc("POST /v1/billing/portal", h.available(h.portal))
	mux.HandleFunc("GET /v1/billing/status", h.status)
	mux.HandleFunc("POST /v1/webhooks/stripe", h.available(h.webhook))
}

type errorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Source  string `json:"source,omitempty"`
	Message string `json:"message"`
}

type urlResponse struct {
	URL string `json:"url"`
}

type statusResponse struct {
	Available           bool    `json:"available"`
	LastCheckoutOutcome *string `json:"lastCheckoutOutcome"`
	TrialAvailable      bool    `json:"trialAvailable"`
	PlayAvailable       bool    `json:"playAvailable,omitempty"`

	ScheduledChange *scheduledChangeResponse `json:"scheduledChange,omitempty"`
}

type scheduledChangeResponse struct {
	Plan     string               `json:"plan"`
	StartsAt *platform.DotNetTime `json:"startsAt"`
}

func (h *handler) available(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.svc == nil {
			h.writeError(w, r, http.StatusServiceUnavailable, "billing_unavailable", "Web billing is not available.")
			return
		}
		next(w, r)
	}
}

func (h *handler) checkout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Plan string `json:"plan"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&req); err != nil {
		h.writeError(w, r, http.StatusBadRequest, "invalid_request", "The request body is not valid.")
		return
	}
	url, err := h.svc.checkout(r.Context(), auth.Subject(r.Context()), req.Plan)
	h.writeURL(w, r, url, err)
}

func (h *handler) portal(w http.ResponseWriter, r *http.Request) {
	url, err := h.svc.portal(r.Context(), auth.Subject(r.Context()))
	h.writeURL(w, r, url, err)
}

func (h *handler) writeURL(w http.ResponseWriter, r *http.Request, url string, err error) {
	var subscribed *alreadySubscribedError
	switch {
	case err == nil:
		h.writeJSON(w, r, http.StatusOK, urlResponse{URL: url})
	case errors.Is(err, errInvalidPlan):
		h.writeError(w, r, http.StatusBadRequest, "invalid_plan", "Unknown plan.")
	case errors.As(err, &subscribed):
		h.writeJSON(w, r, http.StatusConflict, errorResponse{
			Error: "already_subscribed", Code: "already_subscribed", Source: string(subscribed.source),
			Message: "You already have a subscription.",
		})
	case errors.Is(err, errNoBillingAccount):
		h.writeError(w, r, http.StatusNotFound, "no_billing_account", "There is no billing account.")
	case errors.Is(err, profiles.ErrNotFound):
		h.writeError(w, r, http.StatusNotFound, "user_not_found", "No profile was found.")
	default:
		platform.RespondRequestError(w, r, h.logger, "billing request failed", err)
	}
}

// status always answers 200 to a signed-in user: a failure reads as no outcome,
// no trial or no scheduled change.
func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	res := statusResponse{Available: h.svc != nil, PlayAvailable: h.playAvailable}
	if h.svc != nil {
		outcome, err := h.svc.lastCheckoutOutcome(r.Context(), auth.Subject(r.Context()))
		if err != nil {
			h.logger.ErrorContext(r.Context(), "read checkout outcome", "error", err)
		}
		if outcome != "" {
			res.LastCheckoutOutcome = &outcome
		}
		if res.TrialAvailable, err = h.svc.trialAvailable(r.Context(), auth.Subject(r.Context())); err != nil {
			h.logger.ErrorContext(r.Context(), "read trial availability", "error", err)
		}
		next, startsAt, err := h.svc.scheduledChange(r.Context(), auth.Subject(r.Context()))
		if err != nil {
			h.logger.ErrorContext(r.Context(), "read scheduled plan change", "error", err)
		}
		if next != "" {
			res.ScheduledChange = &scheduledChangeResponse{Plan: next, StartsAt: platform.DotNetTimePtr(&startsAt)}
		}
	}
	h.writeJSON(w, r, http.StatusOK, res)
}

// webhook answers 400 for a bad signature and 500 only for a failure that a
// Stripe retry can fix.
func (h *handler) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBytes))
	if err != nil {
		h.writeError(w, r, http.StatusBadRequest, "invalid_request", "The request body is not valid.")
		return
	}
	evt, err := parseWebhook(body, r.Header.Get("Stripe-Signature"), h.svc.cfg.WebhookSecret)
	if err != nil {
		h.writeError(w, r, http.StatusBadRequest, "invalid_signature", "The signature is not valid.")
		return
	}
	if err := h.svc.handleEvent(r.Context(), evt); err != nil {
		platform.RespondRequestError(w, r, h.logger, "stripe webhook failed", err, "eventType", evt.Type)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *handler) writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	h.writeJSON(w, r, status, errorResponse{Error: code, Code: code, Message: message})
}

func (h *handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := httputil.EncodeJSON(v)
	if err != nil {
		platform.RespondRequestError(w, r, h.logger, "encode response", err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil { //nolint:gosec // G705 false positive: the body is JSON served as JSON
		h.logger.ErrorContext(r.Context(), "write response", "error", err)
	}
}
