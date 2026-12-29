package playbilling

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/httputil"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

const (
	maxRequestBytes = 64 << 10
	maxPurchases    = 10
	maxTokenBytes   = 2048
)

const verifyEventType = "verify_play"

type handler struct {
	svc    *Service
	logger *slog.Logger
}

// Routes registers the verify route, which needs a signed-in user, and the
// Real-time Developer Notifications webhook. A nil Service means Play billing
// is off and both answer 503 billing_unavailable.
//
//	POST /v1/subscriptions/verify-play
//	{"purchases":[{"productId":"uk.towncrierapp.pro","purchaseToken":"..."}]}
//
// One request takes 1 to 10 purchases, serving both buy and restore; a token is
// 1 to 2048 bytes and unknown fields are ignored. productId only picks which
// Google endpoint is asked. The reply to a 200 is
//
//	{"tier":"Pro","subscriptionExpiry":"...","entitlements":[],"watchZoneLimit":0,
//	 "inTrial":false,"subscriptionSource":"google",
//	 "purchases":[{"productId":"...","state":"active","acknowledged":true}]}
//
// with purchases in request order and state active, pending, inactive or
// claimed (held by another account). The client re-sends a purchase until
// acknowledged is true and never acknowledges or consumes it itself.
//
// Errors are {"error","message"}: 400 malformed_request or invalid_purchase,
// 404 user_not_found, 409 transaction_already_claimed when nothing in the
// request is the caller's and something is another account's, and 503
// billing_unavailable or store_unavailable (keep local access and retry).
//
//	POST /v1/webhooks/googleplay
//
// takes a Pub/Sub push of at most 1 MiB, anonymous to Auth0 and authenticated
// by Google's OIDC bearer token. 204 means never deliver again: applied,
// repeated, ignored or unusable. 401 is a bad or missing token, 500 a failure
// to retry.
func Routes(mux *http.ServeMux, svc *Service, logger *slog.Logger) {
	h := &handler{svc: svc, logger: logger}
	mux.HandleFunc("POST /v1/subscriptions/verify-play", h.verify)
	mux.HandleFunc("POST /v1/webhooks/googleplay", h.webhook)
}

type purchaseRequest struct {
	ProductID     string `json:"productId"`
	PurchaseToken string `json:"purchaseToken"`
}

type itemResponse struct {
	ProductID    string `json:"productId"`
	State        State  `json:"state"`
	Acknowledged bool   `json:"acknowledged"`
}

type verifyResponse struct {
	Tier               string               `json:"tier"`
	SubscriptionExpiry *platform.DotNetTime `json:"subscriptionExpiry"`
	Entitlements       []string             `json:"entitlements"`
	WatchZoneLimit     int                  `json:"watchZoneLimit"`
	InTrial            bool                 `json:"inTrial"`
	SubscriptionSource *string              `json:"subscriptionSource"`
	Purchases          []itemResponse       `json:"purchases"`
}

type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func decodePurchases(w http.ResponseWriter, r *http.Request) ([]purchaseRequest, bool) {
	var req struct {
		Purchases []purchaseRequest `json:"purchases"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&req); err != nil {
		return nil, false
	}
	if len(req.Purchases) == 0 || len(req.Purchases) > maxPurchases {
		return nil, false
	}
	for _, p := range req.Purchases {
		if p.PurchaseToken == "" || len(p.PurchaseToken) > maxTokenBytes {
			return nil, false
		}
	}
	return req.Purchases, true
}

// verify attempts every purchase even after one fails, so that what can be
// committed is, and only then picks the status.
func (h *handler) verify(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		h.writeError(w, r, http.StatusServiceUnavailable, "billing_unavailable", "Google Play purchases are not available.")
		return
	}
	purchases, ok := decodePurchases(w, r)
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, "malformed_request", "The request body is not valid.")
		return
	}
	ctx, userID := r.Context(), auth.Subject(r.Context())
	profile, err := h.svc.profile(ctx, userID)
	if err != nil {
		platform.RespondRequestError(w, r, h.logger, "verify play purchase", err)
		return
	}
	if profile == nil {
		h.writeError(w, r, http.StatusNotFound, "user_not_found", "No profile was found.")
		return
	}

	var (
		items          = make([]itemResponse, 0, len(purchases))
		mine, claimed  bool
		storeErr, fail error
	)
	origin := Origin{Source: entitlements.EventSourceGoogle, EventType: verifyEventType}
	for _, p := range purchases {
		applied := rejected(RejectionUnknownProduct)
		var err error
		switch p.ProductID {
		case ProductLifetime:
			applied, err = h.svc.ApplyLifetime(ctx, p.PurchaseToken, origin, userID)
		case ProductPersonal, ProductPro:
			applied, err = h.svc.ApplySubscription(ctx, p.PurchaseToken, origin, userID)
		}
		switch {
		case errors.Is(err, ErrUnavailable):
			storeErr = err
			continue
		case err != nil:
			fail = err
			continue
		}
		item := itemResponse{ProductID: p.ProductID, State: applied.State, Acknowledged: applied.Acknowledged}
		switch applied.UserID {
		case "":
		case userID:
			mine = true
		default:
			claimed, item.State = true, StateClaimed
		}
		items = append(items, item)
	}

	switch {
	case storeErr != nil && ctx.Err() == nil:
		h.logger.ErrorContext(ctx, "verify play purchase", "error", storeErr)
		h.writeError(w, r, http.StatusServiceUnavailable, "store_unavailable", "Google Play could not be reached. Try again later.")
	case storeErr != nil || fail != nil:
		platform.RespondRequestError(w, r, h.logger, "verify play purchase", errors.Join(fail, storeErr))
	case mine:
		h.writeEntitlement(w, r, userID, items)
	case claimed:
		h.writeError(w, r, http.StatusConflict, "transaction_already_claimed", "This purchase belongs to another account.")
	default:
		h.writeError(w, r, http.StatusBadRequest, "invalid_purchase", "The purchase could not be verified.")
	}
}

func (h *handler) writeEntitlement(w http.ResponseWriter, r *http.Request, userID string, items []itemResponse) {
	ctx := r.Context()
	profile, err := h.svc.profile(ctx, userID)
	if err != nil || profile == nil {
		platform.RespondRequestError(w, r, h.logger, "load verified subscriber", err)
		return
	}
	grants, err := h.svc.ledger.Grants(ctx, userID)
	if err != nil {
		platform.RespondRequestError(w, r, h.logger, "load verified grants", err)
		return
	}
	now := h.svc.now()
	effective, winner := profile.EffectiveTier(now), entitlements.Resolve(grants, now)
	res := verifyResponse{
		Tier:               effective.String(),
		SubscriptionExpiry: platform.DotNetTimePtr(profile.SubscriptionExpiry),
		Entitlements:       effective.Entitlements(),
		WatchZoneLimit:     effective.WatchZoneLimit(),
		InTrial:            winner.SubscriptionInTrial,
		Purchases:          items,
	}
	if winner.Source != "" {
		source := string(winner.Source)
		res.SubscriptionSource = &source
	}
	h.writeJSON(w, r, http.StatusOK, res)
}

func (h *handler) writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	h.writeJSON(w, r, status, errorResponse{Error: code, Message: message})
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
