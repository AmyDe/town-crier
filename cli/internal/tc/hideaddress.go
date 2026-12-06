package tc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
)

const (
	addressHidesPath = "/v1/admin/address-hides"

	hideAddressUsage = "Usage: tc hide-address (--authority <slug> --address <text> | --postcode <postcode> --number <number>)" +
		" [--note <text>] [--yes]"
	unhideAddressUsage = "Usage: tc unhide-address --id <id> [--yes]"

	noAddressMatches = "No applications match that address. Copy the address exactly as the public page shows it."

	noPostcodeMatches = "No applications match that postcode and number today. " +
		"The rule will still cover future applications at that postcode and number."
)

var (
	postcodeFlag = regexp.MustCompile(`^[a-z]{1,2}[0-9][a-z0-9]?[0-9][a-z]{2}$`)
	numberFlag   = regexp.MustCompile(`^[0-9]{1,4}[a-z]?$`)
)

type addressHide struct {
	ID            int64   `json:"id"`
	AuthorityCode *string `json:"authorityCode"`
	Address       *string `json:"address"`
	Postcode      *string `json:"postcode"`
	Number        *string `json:"number"`
	Note          string  `json:"note"`
	CreatedAt     string  `json:"createdAt"`
	MatchCount    int     `json:"matchCount"`
}

func (h addressHide) displayAddress() string {
	if h.Postcode != nil {
		return strings.TrimSpace(strings.Join([]string{valueOr(h.Number, ""), *h.Postcode}, ", "))
	}
	return orDash(h.Address)
}

func valueOr(s *string, fallback string) string {
	if s == nil {
		return fallback
	}
	return *s
}

type addressMatch struct {
	PlanitName  string  `json:"planitName"`
	Address     string  `json:"address"`
	AppState    *string `json:"appState"`
	StartDate   *string `json:"startDate"`
	DecidedDate *string `json:"decidedDate"`
	ShareURL    string  `json:"shareUrl"`
}

type addressPreviewResponse struct {
	Matches []addressMatch `json:"matches"`
}

type addressHideRequest struct {
	Authority string `json:"authority,omitempty"`
	Address   string `json:"address,omitempty"`
	Postcode  string `json:"postcode,omitempty"`
	Number    string `json:"number,omitempty"`
	Note      string `json:"note"`
}

func (r addressHideRequest) isPostcode() bool { return r.Postcode != "" }

func (r addressHideRequest) previewQuery() url.Values {
	if r.isPostcode() {
		return url.Values{"postcode": {r.Postcode}, "number": {r.Number}}
	}
	return url.Values{"authority": {r.Authority}, "address": {r.Address}}
}

// parseHideAddressFlags accepts exactly one complete set of flags: authority and
// address, or postcode and number. A postcode and number must have the shape the
// API accepts.
func parseHideAddressFlags(args *ParsedArgs) (addressHideRequest, bool) {
	get := func(name string) string {
		v, _ := args.GetOptional(name)
		return strings.TrimSpace(v)
	}
	req := addressHideRequest{
		Authority: get("authority"), Address: get("address"),
		Postcode: get("postcode"), Number: get("number"), Note: get("note"),
	}
	addressKind := req.Authority != "" || req.Address != ""
	postcodeKind := req.Postcode != "" || req.Number != ""
	switch {
	case addressKind == postcodeKind:
		return req, false
	case addressKind:
		return req, req.Authority != "" && req.Address != ""
	}
	compact := strings.ToLower(strings.Join(strings.Fields(req.Postcode), ""))
	return req, postcodeFlag.MatchString(compact) && numberFlag.MatchString(strings.ToLower(req.Number))
}

type addressHideResponse struct {
	Hide    addressHide    `json:"hide"`
	Matches []addressMatch `json:"matches"`
}

// runHideAddress previews before it writes, even with --yes. An address rule
// that matches nothing is never sent. A postcode rule is sent even when it
// matches nothing, so it covers applications that arrive later.
func runHideAddress(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	req, ok := parseHideAddressFlags(args)
	if !ok {
		fmt.Fprintln(env.Err, "Pass --authority with --address, or --postcode (such as AB1 2CD) with --number (such as 22 or 22A), not a mix.")
		fmt.Fprintln(env.Err, hideAddressUsage)
		return exitUsage
	}

	printTarget(env, client)
	var preview addressPreviewResponse
	if err := client.GetJSON(ctx, addressHidesPath+"/preview?"+req.previewQuery().Encode(), &preview); err != nil {
		fmt.Fprintln(env.Err, err.Error())
		return exitRuntime
	}
	if len(preview.Matches) == 0 && !req.isPostcode() {
		fmt.Fprintln(env.Err, noAddressMatches)
		return exitUsage
	}
	if _, yes := args.GetOptional("yes"); !yes {
		if len(preview.Matches) == 0 {
			fmt.Fprintln(env.Out, noPostcodeMatches)
			fmt.Fprintln(env.Out, "Run again with --yes to store the rule.")
			return exitOK
		}
		writeAddressMatches(env.Out, preview.Matches)
		fmt.Fprintln(env.Out, "Run again with --yes to hide these applications from the public pages.")
		return exitOK
	}
	return addAddressHide(ctx, client, env, req)
}

func addAddressHide(ctx context.Context, client *Client, env Env, req addressHideRequest) int {
	resp, err := client.Post(ctx, addressHidesPath, req)
	if err != nil {
		fmt.Fprintf(env.Err, "API error: %s\n", err)
		return exitRuntime
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusUnprocessableEntity {
		fmt.Fprintln(env.Err, noAddressMatches)
		return exitUsage
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		reportAPIStatus(env, resp)
		return exitRuntime
	}

	var out addressHideResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRespBytes)).Decode(&out); err != nil {
		fmt.Fprintf(env.Err, "The address is hidden, but the response could not be read: %s\n", err)
		return exitRuntime
	}
	if resp.StatusCode == http.StatusOK {
		fmt.Fprintf(env.Out, "Already hidden (rule %d).\n", out.Hide.ID)
	} else {
		fmt.Fprintf(env.Out, "Stored hide rule %d.\n", out.Hide.ID)
	}
	if len(out.Matches) > 0 {
		writeAddressMatches(env.Out, out.Matches)
	}
	return exitOK
}

func runListHiddenAddresses(ctx context.Context, client *Client, env Env, _ *ParsedArgs) int {
	var hides []addressHide
	if err := client.GetJSON(ctx, addressHidesPath, &hides); err != nil {
		fmt.Fprintln(env.Err, err.Error())
		return exitRuntime
	}
	writeAddressHides(env.Out, hides)
	return exitOK
}

func runUnhideAddress(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	raw, _ := args.GetOptional("id")
	id, ok := parseStrictInt(raw)
	if !ok {
		fmt.Fprintln(env.Err, "Pass --id as a whole number.")
		fmt.Fprintln(env.Err, unhideAddressUsage)
		return exitUsage
	}

	printTarget(env, client)
	if _, yes := args.GetOptional("yes"); !yes {
		return showAddressHide(ctx, client, env, int64(id))
	}

	resp, err := client.do(ctx, http.MethodDelete, addressHidesPath+"/"+strconv.Itoa(id), nil)
	if err != nil {
		fmt.Fprintf(env.Err, "API error: %s\n", err)
		return exitRuntime
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		reportUnknownHide(env, int64(id))
		return exitUsage
	}
	if resp.StatusCode != http.StatusNoContent {
		reportAPIStatus(env, resp)
		return exitRuntime
	}
	fmt.Fprintf(env.Out, "Removed hide rule %d.\n", id)
	return exitOK
}

// showAddressHide reads the list because the API has no single-rule endpoint.
func showAddressHide(ctx context.Context, client *Client, env Env, id int64) int {
	var hides []addressHide
	if err := client.GetJSON(ctx, addressHidesPath, &hides); err != nil {
		fmt.Fprintln(env.Err, err.Error())
		return exitRuntime
	}
	i := slices.IndexFunc(hides, func(h addressHide) bool { return h.ID == id })
	if i < 0 {
		reportUnknownHide(env, id)
		return exitUsage
	}
	writeAddressHides(env.Out, hides[i:i+1])
	fmt.Fprintln(env.Out, "Run again with --yes to remove this rule.")
	return exitOK
}

func reportUnknownHide(env Env, id int64) {
	fmt.Fprintf(env.Err, "No hide rule with id %d. Run 'tc list-hidden-addresses' to see the rules.\n", id)
}

func reportAPIStatus(env Env, resp *http.Response) {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	fmt.Fprintf(env.Err, "API error (%d): %s\n", resp.StatusCode, body)
}

func writeAddressMatches(w io.Writer, matches []addressMatch) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "REFERENCE\tSTATE\tSTART\tDECIDED\tADDRESS\tSHARE URL")
	for _, m := range matches {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			m.PlanitName, orDash(m.AppState), orDash(m.StartDate), orDash(m.DecidedDate), m.Address, m.ShareURL)
	}
	_ = tw.Flush()
}

func writeAddressHides(w io.Writer, hides []addressHide) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tAUTHORITY\tADDRESS\tNOTE\tCREATED\tMATCHES")
	for _, h := range hides {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%d\n",
			h.ID, orDash(h.AuthorityCode), h.displayAddress(), orDash(&h.Note), datePart(&h.CreatedAt), h.MatchCount)
	}
	_ = tw.Flush()
}

func orDash(s *string) string {
	if s == nil || *s == "" {
		return "-"
	}
	return *s
}
