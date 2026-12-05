package tc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
)

const (
	addressHidesPath = "/v1/admin/address-hides"

	hideAddressUsage   = "Usage: tc hide-address --authority <slug> --address <text> [--note <text>] [--yes]"
	unhideAddressUsage = "Usage: tc unhide-address --id <id> [--yes]"

	noAddressMatches = "No applications match that address. Copy the address exactly as the public page shows it."
)

type addressHide struct {
	ID            int64  `json:"id"`
	AuthorityCode string `json:"authorityCode"`
	Address       string `json:"address"`
	Note          string `json:"note"`
	CreatedAt     string `json:"createdAt"`
	MatchCount    int    `json:"matchCount"`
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
	Authority string `json:"authority"`
	Address   string `json:"address"`
	Note      string `json:"note"`
}

type addressHideResponse struct {
	Hide    addressHide    `json:"hide"`
	Matches []addressMatch `json:"matches"`
}

// runHideAddress previews before it writes, even with --yes, so an address that
// matches nothing is never sent as a rule.
func runHideAddress(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	authority, _ := args.GetOptional("authority")
	address, _ := args.GetOptional("address")
	note, _ := args.GetOptional("note")
	authority, address = strings.TrimSpace(authority), strings.TrimSpace(address)
	if authority == "" || address == "" {
		fmt.Fprintln(env.Err, "Pass both --authority and --address.")
		fmt.Fprintln(env.Err, hideAddressUsage)
		return exitUsage
	}

	printTarget(env, client)
	query := url.Values{"authority": {authority}, "address": {address}}
	var preview addressPreviewResponse
	if err := client.GetJSON(ctx, addressHidesPath+"/preview?"+query.Encode(), &preview); err != nil {
		fmt.Fprintln(env.Err, err.Error())
		return exitRuntime
	}
	if len(preview.Matches) == 0 {
		fmt.Fprintln(env.Err, noAddressMatches)
		return exitUsage
	}
	if _, yes := args.GetOptional("yes"); !yes {
		writeAddressMatches(env.Out, preview.Matches)
		fmt.Fprintln(env.Out, "Run again with --yes to hide these applications from the public pages.")
		return exitOK
	}
	return addAddressHide(ctx, client, env, addressHideRequest{Authority: authority, Address: address, Note: note})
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
	writeAddressMatches(env.Out, out.Matches)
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
			h.ID, h.AuthorityCode, h.Address, orDash(&h.Note), datePart(&h.CreatedAt), h.MatchCount)
	}
	_ = tw.Flush()
}

func orDash(s *string) string {
	if s == nil || *s == "" {
		return "-"
	}
	return *s
}
