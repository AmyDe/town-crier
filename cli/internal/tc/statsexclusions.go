package tc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"text/tabwriter"
)

const (
	statsExclusionPath  = "/v1/admin/users/stats-exclusion"
	excludedDomainsPath = "/v1/admin/stats/excluded-domains"

	excludeFromStatsUsage = "Usage: tc exclude-from-stats (--email <email> | --user-id <id>)"
	includeInStatsUsage   = "Usage: tc include-in-stats (--email <email> | --user-id <id>)"
	addDomainUsage        = "Usage: tc add-excluded-domain --domain <domain>"
	removeDomainUsage     = "Usage: tc remove-excluded-domain --domain <domain>"
)

type statsExclusionRequest struct {
	Email    string `json:"email,omitempty"`
	UserID   string `json:"userId,omitempty"`
	Excluded bool   `json:"excluded"`
}

type statsExclusionResponse struct {
	UserID   string  `json:"userId"`
	Email    *string `json:"email"`
	Excluded bool    `json:"excluded"`
}

type excludedDomainsResponse struct {
	Domains []struct {
		Domain    string `json:"domain"`
		CreatedAt string `json:"createdAt"`
	} `json:"domains"`
}

type excludedDomainResponse struct {
	Domain string `json:"domain"`
}

func runExcludeFromStats(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	return runSetStatsExclusion(ctx, client, env, args, true, excludeFromStatsUsage)
}

func runIncludeInStats(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	return runSetStatsExclusion(ctx, client, env, args, false, includeInStatsUsage)
}

func runSetStatsExclusion(ctx context.Context, client *Client, env Env, args *ParsedArgs, excluded bool, usage string) int {
	email, _ := args.GetOptional("email")
	userID, _ := args.GetOptional("user-id")
	email, userID = strings.TrimSpace(email), strings.TrimSpace(userID)
	if (email == "") == (userID == "") {
		fmt.Fprintln(env.Err, "Pass exactly one of --email or --user-id")
		fmt.Fprintln(env.Err, usage)
		return exitUsage
	}

	printTarget(env, client)
	resp, err := client.Put(ctx, statsExclusionPath, statsExclusionRequest{Email: email, UserID: userID, Excluded: excluded})
	if err != nil {
		fmt.Fprintf(env.Err, "API error: %s\n", err)
		return exitRuntime
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		fmt.Fprintf(env.Err, "User not found: %s\n", email+userID)
		return exitRuntime
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reportAPIStatus(env, resp)
		return exitRuntime
	}
	var out statsExclusionResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRespBytes)).Decode(&out); err != nil {
		fmt.Fprintf(env.Err, "Could not read API response: %s\n", err)
		return exitRuntime
	}
	verb := "included in"
	if out.Excluded {
		verb = "excluded from"
	}
	fmt.Fprintf(env.Out, "%s (%s) is now %s stats\n", out.UserID, emailCell(out.Email), verb)
	return exitOK
}

func runListExcludedDomains(ctx context.Context, client *Client, env Env, _ *ParsedArgs) int {
	var resp *excludedDomainsResponse
	if err := client.GetJSON(ctx, excludedDomainsPath, &resp); err != nil {
		fmt.Fprintln(env.Err, err.Error())
		return exitRuntime
	}
	if resp == nil || len(resp.Domains) == 0 {
		fmt.Fprintln(env.Out, "No excluded domains.")
		return exitOK
	}
	tw := tabwriter.NewWriter(env.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "DOMAIN\tADDED")
	for _, d := range resp.Domains {
		created := d.CreatedAt
		fmt.Fprintf(tw, "%s\t%s\n", d.Domain, datePart(&created))
	}
	_ = tw.Flush()
	return exitOK
}

func runAddExcludedDomain(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	domain, ok := requireDomainFlag(env, args, addDomainUsage)
	if !ok {
		return exitUsage
	}
	printTarget(env, client)
	resp, err := client.Put(ctx, excludedDomainsPath, map[string]string{"domain": domain})
	if err != nil {
		fmt.Fprintf(env.Err, "API error: %s\n", err)
		return exitRuntime
	}
	defer func() { _ = resp.Body.Close() }()
	return reportDomainChange(env, resp, domain, "now excluded from stats")
}

func runRemoveExcludedDomain(ctx context.Context, client *Client, env Env, args *ParsedArgs) int {
	domain, ok := requireDomainFlag(env, args, removeDomainUsage)
	if !ok {
		return exitUsage
	}
	printTarget(env, client)
	resp, err := client.do(ctx, http.MethodDelete, excludedDomainsPath+"/"+url.PathEscape(domain), nil)
	if err != nil {
		fmt.Fprintf(env.Err, "API error: %s\n", err)
		return exitRuntime
	}
	defer func() { _ = resp.Body.Close() }()
	return reportDomainChange(env, resp, domain, "no longer excluded from stats")
}

func requireDomainFlag(env Env, args *ParsedArgs, usage string) (string, bool) {
	domain, err := args.GetRequired("domain")
	if err != nil || strings.TrimSpace(domain) == "" {
		fmt.Fprintln(env.Err, "Missing required argument: --domain")
		fmt.Fprintln(env.Err, usage)
		return "", false
	}
	return strings.TrimSpace(domain), true
}

func reportDomainChange(env Env, resp *http.Response, domain, outcome string) int {
	switch {
	case resp.StatusCode == http.StatusNotFound:
		fmt.Fprintf(env.Err, "Domain not in the excluded list: %s\n", domain)
		return exitRuntime
	case resp.StatusCode == http.StatusBadRequest:
		fmt.Fprintf(env.Err, "Invalid domain: %s (use a plain domain such as example.com)\n", domain)
		return exitUsage
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		reportAPIStatus(env, resp)
		return exitRuntime
	}
	var out excludedDomainResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRespBytes)).Decode(&out); err != nil || out.Domain == "" {
		out.Domain = domain
	}
	fmt.Fprintf(env.Out, "%s is %s\n", out.Domain, outcome)
	return exitOK
}
