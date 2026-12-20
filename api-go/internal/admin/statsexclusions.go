package admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type exclusionRequest struct {
	Email    string `json:"email"`
	UserID   string `json:"userId"`
	Excluded *bool  `json:"excluded"`
}

type exclusionResult struct {
	UserID   string  `json:"userId"`
	Email    *string `json:"email"`
	Excluded bool    `json:"excluded"`
}

// setStatsExclusion implements PUT /v1/admin/users/stats-exclusion: set or clear
// the exclude-from-stats flag for one account, addressed by exactly one of
// email or userId. The write touches only that column. A missing account is a
// bodyless 404.
func (h *handler) setStatsExclusion(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req exclusionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Excluded == nil || (req.Email == "") == (req.UserID == "") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	userID := req.UserID
	if req.Email != "" {
		p, err := h.profiles.GetByEmail(r.Context(), req.Email)
		if err != nil {
			h.failExclusion(w, r, "stats exclusion: find by email", err)
			return
		}
		userID = p.UserID
	}
	email, err := h.profiles.SetExcludeFromStats(r.Context(), userID, *req.Excluded)
	if err != nil {
		h.failExclusion(w, r, "stats exclusion: set flag", err)
		return
	}
	h.writeJSON(r, w, exclusionResult{UserID: userID, Email: email, Excluded: *req.Excluded})
}

func (h *handler) failExclusion(w http.ResponseWriter, r *http.Request, op string, err error) {
	if errors.Is(err, profiles.ErrNotFound) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	failRequest(h.logger, w, r, op, err)
}

type excludedDomainItem struct {
	Domain    string `json:"domain"`
	CreatedAt string `json:"createdAt"` // RFC3339
}

type excludedDomainsResult struct {
	Domains []excludedDomainItem `json:"domains"`
}

type excludedDomainRequest struct {
	Domain string `json:"domain"`
}

type excludedDomainResult struct {
	Domain string `json:"domain"`
}

// listExcludedDomains implements GET /v1/admin/stats/excluded-domains.
func (h *handler) listExcludedDomains(w http.ResponseWriter, r *http.Request) {
	domains, err := h.profiles.ListExcludedDomains(r.Context())
	if err != nil {
		failRequest(h.logger, w, r, "list excluded domains", err)
		return
	}
	items := make([]excludedDomainItem, 0, len(domains))
	for _, d := range domains {
		items = append(items, excludedDomainItem{Domain: d.Domain, CreatedAt: d.CreatedAt.Format(time.RFC3339)})
	}
	h.writeJSON(r, w, excludedDomainsResult{Domains: items})
}

// addExcludedDomain implements PUT /v1/admin/stats/excluded-domains: the domain
// is normalised (trimmed, lower-cased, leading @ stripped) and added
// idempotently. An invalid domain is a bodyless 400.
func (h *handler) addExcludedDomain(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req excludedDomainRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	domain, err := profiles.NormalizeExcludedDomain(req.Domain)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := h.profiles.AddExcludedDomain(r.Context(), domain); err != nil {
		failRequest(h.logger, w, r, "add excluded domain", err)
		return
	}
	h.writeJSON(r, w, excludedDomainResult{Domain: domain})
}

// removeExcludedDomain implements DELETE /v1/admin/stats/excluded-domains/{domain}.
// A domain that is not listed is a bodyless 404.
func (h *handler) removeExcludedDomain(w http.ResponseWriter, r *http.Request) {
	domain, err := profiles.NormalizeExcludedDomain(strings.TrimSpace(r.PathValue("domain")))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := h.profiles.RemoveExcludedDomain(r.Context(), domain); err != nil {
		h.failExclusion(w, r, "remove excluded domain", err)
		return
	}
	h.writeJSON(r, w, excludedDomainResult{Domain: domain})
}
