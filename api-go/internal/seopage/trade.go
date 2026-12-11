package seopage

import (
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/authorities"
	"github.com/AmyDe/town-crier/api-go/internal/seocatalog"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

const leadsPath = "leads"

var tradeWhy = map[string]string{
	"builders":               "Someone who applies for an extension or a loft conversion needs a builder, and most haven't picked one yet.",
	"kitchen_bathroom":       "Extensions, conversions and new homes nearly always mean a new kitchen or bathroom.",
	"scaffolders":            "Most two-storey extensions, loft conversions and roof jobs need scaffolding.",
	"tree_surgeons":          "Work to protected trees needs consent first, so the application turns up before the job does.",
	"developers":             "New homes, flat conversions, changes of use and demolitions, the week they're submitted.",
	"landscapers":            "Garden rooms, driveways, walls, fences and patios that needed planning permission.",
	"window_door_installers": "Porches, conservatories and new windows and doors that need permission first.",
	"loft_roofers":           "Loft conversions, dormers and roof changes, from the day they're submitted.",
	"shopfitters_signs":      "New shopfronts, commercial fit-outs and signs that need consent.",
	"heritage":               "Work to a listed building needs listed building consent, and usually a specialist.",
	"renewables":             "Solar panels, heat pumps, EV chargers and batteries that need planning permission.",
	"agricultural_builders":  "New and altered farm buildings.",
	"render_insulation":      "Render, cladding and external wall insulation that needs permission.",
}

type tradeBreakdownRow struct {
	Label string
	Count int
	Href  string
}

type tradeBreakdown struct {
	Heading       string
	Rows          []tradeBreakdownRow
	AllTradesHref string
}

type tradeCouncil struct {
	Href  string
	Name  string
	Count int
}

type tradeView struct {
	Layout        layout
	Trade         string
	BottomHeading string
	DataUpdated   string
	Lead          string
	Why           string
	InlineHref    string
	Tags          []string
	ListHeading   string
	Items         []ledgerItem
	Councils      []tradeCouncil
	Others        []linkView
	BottomHref    string
	QR            template.HTML
}

type leadsRow struct {
	Href  string
	Label string
	Meta  string
}

type leadsView struct {
	Layout    layout
	StoreHref string
	Rows      []leadsRow
}

func tradeCampaign(group string) string { return "seo-trd-" + group }

func tradeNoun(label string) string {
	r, size := utf8.DecodeRuneInString(label)
	return string(unicode.ToLower(r)) + label[size:]
}

func groupsByKey() map[string]tagging.Group {
	out := map[string]tagging.Group{}
	for _, g := range tagging.Groups() {
		out[g.Key] = g
	}
	return out
}

var authorityLookup = sync.OnceValue(authorities.NewLookup)

// tradeSlugFor prefers the published authority page's path and falls back to the
// full authority list, because a trade page lists applications from councils
// that have no page of their own.
func tradeSlugFor(pages []seocatalog.Page) slugFunc {
	published := make(map[string]string, len(pages))
	for i := range pages {
		published[pages[i].AuthorityCode] = pages[i].Path
	}
	return func(app *applications.PlanningApplication) string {
		if slug, ok := published[strconv.Itoa(app.AreaID)]; ok {
			return slug
		}
		slug, _ := authorityLookup().SlugForAreaID(app.AreaID)
		return slug
	}
}

func buildBreakdown(heading string, counts []seocatalog.TradeCount, published map[string]bool, indexPublished bool) *tradeBreakdown {
	groups := groupsByKey()
	b := &tradeBreakdown{Heading: heading}
	for _, c := range counts {
		g, ok := groups[c.Group]
		if !ok || c.Count < 1 {
			continue
		}
		row := tradeBreakdownRow{Label: g.Label, Count: c.Count}
		if published[c.Group] {
			row.Href = "/planning/" + leadsPath + "/" + seocatalog.TradeSlug(c.Group)
		}
		b.Rows = append(b.Rows, row)
	}
	if len(b.Rows) == 0 {
		return nil
	}
	if indexPublished {
		b.AllTradesHref = "/planning/" + leadsPath
	}
	return b
}

func buildTradeView(now time.Time, page seocatalog.Page, apps []applications.PlanningApplication, slugFor slugFunc, tradePages []seocatalog.Page) (tradeView, error) {
	group, ok := seocatalog.TradeGroupForSlug(strings.TrimPrefix(page.Path, leadsPath+"/"))
	if !ok {
		return tradeView{}, fmt.Errorf("trade page %q: %w", page.Path, seocatalog.ErrUnknownTradePage)
	}
	g := groupsByKey()[group]
	trade := tradeNoun(g.Label)
	canonical := pagePath(page.Path)
	leadsCanonical := pagePath(leadsPath)
	count := page.Total
	leadSentence := fmt.Sprintf("%d new planning applications in the last 30 days that usually mean work for %s.", count, trade)

	ld, err := jsonLD(
		itemListLD("Planning leads for "+trade, canonical, slugFor, apps),
		datasetLD("Planning leads for "+trade, leadSentence, canonical),
		breadcrumbLD(listItem(1, "Town Crier", siteOrigin+"/"), listItem(2, "Planning applications", siteOrigin+"/planning"),
			listItem(3, "Leads by trade", leadsCanonical), listItem(4, g.Label, canonical)),
	)
	if err != nil {
		return tradeView{}, err
	}
	l := newLayout(now, attributionLines)
	l.Title = "Planning leads for " + trade + " | Town Crier"
	l.MetaDescription = leadSentence + " See where they are, council by council."
	l.OGTitle = "Planning leads for " + trade
	l.Canonical = canonical
	l.JSONLD = ld
	l.HeaderCTA = appStoreURL("seo-trd-hdr")
	l.Crumbs = []crumb{{"Town Crier", "/"}, {"Planning applications", "/planning"}, {"Leads by trade", "/planning/" + leadsPath}, {g.Label, ""}}

	prefix := tradeCampaign(group)
	qrCode, err := qrSVG(appStoreURL(prefix+"-qr"), "QR code linking to Town Crier on the App Store")
	if err != nil {
		return tradeView{}, err
	}
	v := tradeView{
		Layout:        l,
		Trade:         trade,
		BottomHeading: "Hear about the next one first",
		DataUpdated:   dataUpdatedLine(page.Lastmod),
		Lead:          leadSentence,
		Why:           tradeWhy[group],
		InlineHref:    appStoreURL(prefix + "-inline"),
		ListHeading:   fmt.Sprintf("The latest %d", len(apps)),
		Items:         buildLedger(apps, slugFor, "Town Crier watches the area you cover and tells you when a matching application comes in.", appStoreURL(prefix+"-mid")),
		BottomHref:    appStoreURL(prefix + "-btm"),
		QR:            qrCode,
	}
	tagLabels := map[string]string{}
	for _, t := range tagging.Tags() {
		tagLabels[t.Key] = t.Label
	}
	for _, tag := range g.Tags {
		v.Tags = append(v.Tags, tagLabels[tag])
	}
	for _, c := range page.AuthorityCounts {
		v.Councils = append(v.Councils, tradeCouncil{Href: "/planning/" + c.Slug, Name: c.Name, Count: c.Count})
	}
	for i := range tradePages {
		if tradePages[i].Path != page.Path {
			v.Others = append(v.Others, linkView{Href: "/planning/" + tradePages[i].Path, Text: tradePages[i].DisplayName})
		}
	}
	return v, nil
}

func buildLeadsView(now time.Time, page seocatalog.Page) (leadsView, error) {
	canonical := pagePath(leadsPath)
	groups := groupsByKey()
	items := make([]any, 0, len(page.TradeCounts))
	rows := make([]leadsRow, 0, len(page.TradeCounts))
	for i, c := range page.TradeCounts {
		g, ok := groups[c.Group]
		slug := seocatalog.TradeSlug(c.Group)
		if !ok || slug == "" {
			continue
		}
		href := "/planning/" + leadsPath + "/" + slug
		items = append(items, listItem(i+1, g.Label, pagePath(leadsPath+"/"+slug)))
		rows = append(rows, leadsRow{Href: href, Label: g.Label, Meta: fmt.Sprintf("%d in the last 30 days", c.Count)})
	}
	ld, err := jsonLD(
		map[string]any{
			"@context": "https://schema.org", "@type": "ItemList", "name": "Planning leads by trade",
			"url": canonical, "numberOfItems": len(items), "itemListElement": items,
		},
		breadcrumbLD(listItem(1, "Town Crier", siteOrigin+"/"), listItem(2, "Planning applications", siteOrigin+"/planning"),
			listItem(3, "Leads by trade", canonical)),
	)
	if err != nil {
		return leadsView{}, err
	}
	store := appStoreURL("seo-trd-index")
	l := newLayout(now, attributionLines)
	l.Title = "Planning leads by trade | Town Crier"
	l.MetaDescription = "New planning applications sorted by the trades they usually need. Counts cover the last 30 days."
	l.OGTitle = "Planning leads by trade"
	l.Canonical = canonical
	l.JSONLD = ld
	l.HeaderCTA = store
	l.Crumbs = []crumb{{"Town Crier", "/"}, {"Planning applications", "/planning"}, {"Leads by trade", ""}}
	return leadsView{Layout: l, StoreHref: store, Rows: rows}, nil
}
