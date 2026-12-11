package seopage

import (
	"encoding/xml"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/seocatalog"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

func TestTradeWhy_EveryTradeGroupHasAWhyLine(t *testing.T) {
	t.Parallel()
	for _, g := range tagging.Groups() {
		why, ok := tradeWhy[g.Key]
		if g.Key == "other" {
			if ok {
				t.Error("other has a why line")
			}
			continue
		}
		if !ok || why == "" {
			t.Errorf("group %q has no why line", g.Key)
		}
		if strings.ContainsAny(why, "—–") {
			t.Errorf("why line for %q has a dash: %q", g.Key, why)
		}
	}
}

var campaignToken = regexp.MustCompile(`[?&]ct=([^&"]+)`)

func TestTradeCampaignTokens_AtMostFortyCharacters(t *testing.T) {
	t.Parallel()
	keys := seocatalog.TradeGroupKeys()
	tokens := make([]string, 0, 2+4*len(keys))
	tokens = append(tokens, "seo-trd-hdr", "seo-trd-index")
	for _, key := range keys {
		for _, suffix := range []string{"-inline", "-mid", "-btm", "-qr"} {
			tokens = append(tokens, tradeCampaign(key)+suffix)
		}
	}
	for _, tok := range tokens {
		raw := campaignToken.FindStringSubmatch(appStoreURL(tok))
		if raw == nil {
			t.Fatalf("no ct in App Store URL for %q", tok)
		}
		ct, err := url.QueryUnescape(raw[1])
		if err != nil || len(ct) > 40 {
			t.Errorf("token %q is %d characters (err %v), want at most 40", ct, len(ct), err)
		}
	}
}

func TestRoutes_TradePage(t *testing.T) {
	t.Parallel()
	resp := get(t, newTestMux(t, loadFixture(t)), "/planning/leads/scaffolders", true)
	if resp.Code != 200 {
		t.Fatalf("GET = %d", resp.Code)
	}
	if got := resp.Header.Get("Last-Modified"); got != "Sat, 27 Jun 2026 00:00:00 GMT" {
		t.Errorf("Last-Modified = %q", got)
	}
	f := parseHead(t, []byte(resp.Body))
	if f.Title != "Planning leads for scaffolders | Town Crier" || f.H1 != "Planning leads for scaffolders" ||
		f.OG["og:title"] != "Planning leads for scaffolders" || f.Canonical != "https://towncrierapp.uk/planning/leads/scaffolders" {
		t.Errorf("head = %+v", f)
	}
	if want := "28 new planning applications in the last 30 days that usually mean work for scaffolders. See where they are, council by council."; f.Description != want {
		t.Errorf("description = %q, want %q", f.Description, want)
	}
	for _, want := range []string{
		`<p class="lead">28 new planning applications in the last 30 days that usually mean work for scaffolders. Most two-storey extensions, loft conversions and roof jobs need scaffolding.</p>`,
		`>Get these leads on your phone →</a>`,
		`<h2 class="cta__heading">Hear about the next one first</h2>`,
		`<p class="ledgerCta__body">Town Crier watches the area you cover and tells you when a matching application comes in. Free to download.</p>`,
		`<h2>What counts</h2>`,
		`We count applications tagged with any of these:`,
		`<li>Rear and side extensions</li>`,
		`<li>Render, cladding and wall insulation</li>`,
		`The latest 25</h2>`,
		`<h2>Where the work is</h2>`,
		`The councils with the most of these in the last 30 days.`,
		`<li><a href="/planning/basingstoke-and-deane">Basingstoke and Deane</a>: 9</li>`,
		`<li><a href="/planning/cornwall">Cornwall</a>: 8</li>`,
		`<h2>How this works</h2>`,
		`Town Crier reads the description on every planning application and tags it by the type of work. A computer model does the tagging, so now and then it gets one wrong. Work that doesn't need planning permission never reaches the council, so it won't show up here.`,
		`With Town Crier Pro you draw the area you cover, pick your trades, and get a notification when a matching application comes in. The full list for your area is in the app.`,
		`<h2>Other trades</h2>`,
		`<a href="/planning/leads/builders">Builders</a>`,
		`<a href="/planning/leads/kitchen-and-bathroom-fitters">Kitchen and bathroom fitters</a>`,
		`ct=seo-trd-scaffolders-inline`, `ct=seo-trd-scaffolders-mid`, `ct=seo-trd-scaffolders-btm`, `ct=seo-trd-hdr`,
		`Last application update 27 Jun 2026`,
		`>Leads by trade</a>`,
	} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
	if strings.Contains(resp.Body, `href="/planning/leads/scaffolders">Scaffolders`) {
		t.Error("other trades links to the page itself")
	}
	if n := strings.Count(resp.Body, `class="ledgerRow"`); n != 25 {
		t.Errorf("ledger rows = %d, want 25", n)
	}
	if n := strings.Count(resp.Body, `class="ledgerCta"`); n != 1 {
		t.Errorf("mid-list CTAs = %d, want 1", n)
	}
	if n := strings.Count(resp.Body, `href="https://share.towncrierapp.uk/a/cornwall/`); n == 0 {
		t.Error("no share links to a published authority")
	}
	if strings.Contains(resp.Body, "/a//") {
		t.Error("share link built without an authority slug")
	}
	if strings.Contains(resp.Body, "planning applications for scaffolders") {
		t.Error("trade copy reuses the place-name CTA wording")
	}
	links := strings.Count(resp.Body, `class="ledgerRow__link"`)
	plain := strings.Count(resp.Body, `class="ledgerRow__plain"`)
	if links+plain != 25 || plain == 0 {
		t.Errorf("rows: %d linked, %d plain; want 25 in total with the unknown-authority rows plain", links, plain)
	}
}

func TestTradeSlugFor(t *testing.T) {
	t.Parallel()
	slugFor := tradeSlugFor([]seocatalog.Page{{Path: "cornwall", AuthorityCode: "52"}})
	for _, tc := range []struct {
		name   string
		areaID int
		want   string
	}{
		{"published authority page", 52, "cornwall"},
		{"authority without a page", 384, "aberdeen"},
		{"unknown authority", 999999, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := slugFor(&applications.PlanningApplication{AreaID: tc.areaID}); got != tc.want {
				t.Errorf("slug = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRoutes_UnknownTradeIsNotFound(t *testing.T) {
	t.Parallel()
	resp := get(t, newTestMux(t, loadFixture(t)), "/planning/leads/not-a-trade", true)
	if resp.Code != 404 || !strings.Contains(resp.Body, "Page not found") {
		t.Errorf("GET = %d, want the 404 page", resp.Code)
	}
}

func TestRoutes_LeadsIndex(t *testing.T) {
	t.Parallel()
	resp := get(t, newTestMux(t, loadFixture(t)), "/planning/leads", true)
	if resp.Code != 200 {
		t.Fatalf("GET = %d", resp.Code)
	}
	f := parseHead(t, []byte(resp.Body))
	if f.Title != "Planning leads by trade | Town Crier" || f.H1 != "Planning leads by trade" {
		t.Errorf("head = %+v", f)
	}
	for _, want := range []string{
		`<p class="lead">New planning applications sorted by the trades they usually need. Counts cover the last 30 days.</p>`,
		`<a class="hubList__link" href="/planning/leads/builders">Builders</a>`,
		`60 in the last 30 days`,
		`<a class="hubList__link" href="/planning/leads/scaffolders">Scaffolders</a>`,
		`28 in the last 30 days`,
		`ct=seo-trd-index`,
	} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
	if got := resp.Header.Get("Last-Modified"); got != "Sun, 28 Jun 2026 00:00:00 GMT" {
		t.Errorf("Last-Modified = %q, want the newest trade lastmod", got)
	}
}

func TestRoutes_AuthorityBreakdown(t *testing.T) {
	t.Parallel()
	mux := newTestMux(t, loadFixture(t))
	resp := get(t, mux, "/planning/cornwall", true)
	for _, want := range []string{
		`<h2>Work by trade in Cornwall</h2>`,
		`New applications in the last 30 days, by the trade they usually need.`,
		`<li><a href="/planning/leads/builders">Builders</a>: 14</li>`,
		`<li><a href="/planning/leads/scaffolders">Scaffolders</a>: 8</li>`,
		`<li>Tree surgeons: 3</li>`,
		`<a class="crossLinks__link" href="/planning/leads">All trades →</a>`,
	} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("cornwall lacks %q", want)
		}
	}
	if strings.Index(resp.Body, "Work by trade in") < strings.Index(resp.Body, `class="ledger"`) ||
		strings.Index(resp.Body, "Work by trade in") > strings.Index(resp.Body, "Planning applications by town in Cornwall") {
		t.Error("breakdown is not between the ledger and the town links")
	}
	if got := get(t, mux, "/planning/wrexham", true); strings.Contains(got.Body, "Work by trade") {
		t.Error("authority with no tagged applications shows a breakdown")
	}
}

func TestRoutes_TownBreakdown(t *testing.T) {
	t.Parallel()
	resp := get(t, newTestMux(t, loadFixture(t)), "/planning/basingstoke-and-deane/basingstoke", true)
	for _, want := range []string{
		`<h2>Work by trade in and around Basingstoke</h2>`,
		`<li><a href="/planning/leads/builders">Builders</a>: 4</li>`,
		`<li><a href="/planning/leads/scaffolders">Scaffolders</a>: 2</li>`,
	} {
		if !strings.Contains(resp.Body, want) {
			t.Errorf("town lacks %q", want)
		}
	}
}

func TestRoutes_BreakdownOmitsLinksWhenNoTradePagePublishes(t *testing.T) {
	t.Parallel()
	fs := loadFixture(t)
	var kept []seocatalog.Page
	for _, p := range fs.pages {
		if p.Kind != seocatalog.KindTrade && p.Kind != seocatalog.KindLeads {
			kept = append(kept, p)
		}
	}
	fs.pages = kept
	mux := newTestMux(t, fs)
	body := get(t, mux, "/planning/cornwall", true).Body
	if !strings.Contains(body, `<li>Builders: 14</li>`) || strings.Contains(body, "All trades") {
		t.Error("breakdown should be plain text with no All trades link when nothing publishes")
	}
	if strings.Contains(get(t, mux, "/planning", true).Body, "See planning leads by trade") {
		t.Error("hub links to an unpublished leads index")
	}
}

func TestRoutes_HubLinksToLeadsIndex(t *testing.T) {
	t.Parallel()
	resp := get(t, newTestMux(t, loadFixture(t)), "/planning", true)
	if !strings.Contains(resp.Body, `<a class="crossLinks__link" href="/planning/leads">See planning leads by trade →</a>`) {
		t.Error("hub lacks the leads cross-link")
	}
}

func TestRoutes_SitemapListsLeadsAndTradePages(t *testing.T) {
	t.Parallel()
	resp := get(t, newTestMux(t, loadFixture(t)), "/sitemap.xml", true)
	var doc sitemapDoc
	if err := xml.Unmarshal([]byte(resp.Body), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	got := map[string]string{}
	for _, u := range doc.URLs {
		got[u.Loc] = u.Lastmod
	}
	for loc, want := range map[string]string{
		"https://towncrierapp.uk/planning/leads":                              "2026-06-28",
		"https://towncrierapp.uk/planning/leads/builders":                     "2026-06-28",
		"https://towncrierapp.uk/planning/leads/kitchen-and-bathroom-fitters": "2026-06-24",
		"https://towncrierapp.uk/planning/leads/scaffolders":                  "2026-06-27",
	} {
		if lm, ok := got[loc]; !ok || lm != want {
			t.Errorf("sitemap %s = (%q, %v), want %q", loc, lm, ok, want)
		}
	}
}

func TestRoutes_TradeAndLeadsCopyHasNoDashes(t *testing.T) {
	t.Parallel()
	mux := newTestMux(t, loadFixture(t))
	skip := regexp.MustCompile(`(?s)<(script|style)\b.*?</(script|style)>`)
	for _, path := range []string{"/planning/leads", "/planning/leads/scaffolders", "/planning/cornwall"} {
		body := skip.ReplaceAllString(get(t, mux, path, true).Body, "")
		body = regexp.MustCompile(`(?s)<ul class="ledger">.*?</ul>`).ReplaceAllString(body, "")
		if strings.ContainsAny(body, "—–") {
			t.Errorf("%s copy contains an em or en dash", path)
		}
	}
}
