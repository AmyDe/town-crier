package tc

import (
	"context"
	"errors"
	"fmt"
)

const version = "tc 0.1.0"

const helpText = `tc — Town Crier admin CLI

Usage: tc <command> [options]

Commands:
  generate-offer-codes        Bulk-generate offer codes (single- or multi-use)
  list-offer-codes            List offer codes and their redemption progress
  grant-subscription          Grant or change a user's subscription tier
  list-users                  List users with email, ID, and subscription tier
  delete-user                 Permanently erase a user's account (GDPR erasure)
  stats                       Show aggregate user-base statistics
  exclude-from-stats          Leave one account out of stats (test or friends account)
  include-in-stats            Put an account back into stats
  list-excluded-domains       List email domains left out of stats
  add-excluded-domain         Leave every account on an email domain out of stats
  remove-excluded-domain      Stop excluding an email domain
  polling-status              Show whether dev and prod poll PlanIt
  polling-switch              Move PlanIt polling to dev, to prod, or off
  read-path-switch            Show or set the thin-table switches of one environment
  hide-address                Hide an address's applications from the public pages
  list-hidden-addresses       List the hidden addresses
  unhide-address              Remove a hidden address rule
  help                        Show this help message
  version                     Print version

generate-offer-codes options:
  --count <n>            Number of codes to generate (1-1000, required)
  --tier <tier>          Subscription tier (Personal|Pro, required)
  --duration-days <d>    Duration in days (1-365, required)
  --label <label>        Admin-facing label for the batch (required)
  --max-redemptions <m>  Redemption cap per code (1-10000, default: 1)

list-offer-codes options:
  --label <term>       Filter by label substring (case-insensitive)

list-users options:
  --search <term>      Filter by email substring (case-insensitive)
  --page-size <n>      Results per page (default: 200)

delete-user options:
  --email <email>      Erase every account with this exact email
  --user-id <id>       Erase this user id; finishes an erasure that failed
  --yes                Required; without it nothing is sent
  Pass exactly one. Asks you to type it again before it erases anything.

stats options:
  --commission <pct>   Store commission assumed in the net estimate, 0-99 (default: 15)

exclude-from-stats and include-in-stats options:
  --email <email>      Account email (exact match)
  --user-id <id>       Account user id, for accounts with a relay email
  Pass exactly one. Stats only; access and notifications are unchanged.

add-excluded-domain and remove-excluded-domain options:
  --domain <domain>    Exact email domain, such as example.com (not subdomains)

hide-address options:
  --authority <slug>   Authority slug from the public page URL (required with --address)
  --address <text>     Address exactly as the public page shows it (required with --authority)
  --postcode <pc>      Hide a property by postcode instead, with --number; matches any
                       authority and applications that arrive later
  --number <n>         House number for --postcode, such as 22 or 22A
  --note <text>        Note stored with the rule
  --yes                Store the rule; without it only the matches are shown

unhide-address options:
  --id <id>            Rule ID from list-hidden-addresses (required)
  --yes                Remove the rule; without it the rule is only shown

polling-switch options:
  --to <dev|prod|off>    Environment that polls afterwards (required)
  --reason <text>        Reason stored with the switch
  --allow-missing true   Continue when the other environment has no switch

read-path-switch options:
  --env <dev|prod>       Environment to change (required)
  --thin-sync <on|off>   Keep application_locations in step with applications
  --thin-list <on|off>   Reserved; no read uses it yet
  --thin-map <on|off>    Reserved; no read uses it yet
  --reason <text>        Reason stored with the change
  With no switch flag it only prints the current state.

polling-status, polling-switch and read-path-switch read "environments" (dev and prod, each
with url and apiKey) from the config file and ignore --url and --api-key.

Global options:
  --url <url>          API base URL (overrides config file)
  --api-key <key>      Admin API key (overrides config file)

Config file: ~/.config/tc/config.json`

// Run parses args, resolves config, and dispatches to a command. It returns the
// process exit code and never calls os.Exit, so it stays testable. ctx carries
// cancellation (wired to SIGINT/SIGTERM in main).
func Run(ctx context.Context, env Env, rawArgs []string) int {
	args := ParseArgs(rawArgs)

	switch args.Command {
	case "version":
		fmt.Fprintln(env.Out, version)
		return exitOK
	case "help":
		fmt.Fprintln(env.Out, helpText)
		return exitOK
	case "polling-status", "polling-switch", "read-path-switch":
		cfgs, err := LoadEnvironments(DefaultConfigPath())
		if err != nil {
			fmt.Fprintln(env.Err, err.Error())
			return exitUsage
		}
		switch args.Command {
		case "polling-status":
			return runPollingStatus(ctx, cfgs, env)
		case "read-path-switch":
			return runReadPathSwitch(ctx, cfgs, env, args)
		default:
			return runPollingSwitch(ctx, cfgs, env, args, realPollingClock)
		}
	}

	cfg, err := LoadConfig(DefaultConfigPath(), optionalPtr(args.GetOptional("url")), optionalPtr(args.GetOptional("api-key")))
	if err != nil {
		path := DefaultConfigPath()
		switch {
		case errors.Is(err, ErrURLNotConfigured):
			fmt.Fprintf(env.Err, "API URL not configured. Set 'url' in %s or pass --url.\n", path)
		case errors.Is(err, ErrAPIKeyNotConfigured):
			fmt.Fprintf(env.Err, "API key not configured. Set 'apiKey' in %s or pass --api-key.\n", path)
		default:
			fmt.Fprintln(env.Err, err.Error())
		}
		return exitUsage
	}

	client := NewClient(cfg)

	switch args.Command {
	case "generate-offer-codes":
		return runGenerateOfferCodes(ctx, client, env, args)
	case "list-offer-codes":
		return runListOfferCodes(ctx, client, env, args)
	case "grant-subscription":
		return runGrantSubscription(ctx, client, env, args)
	case "list-users":
		return runListUsers(ctx, client, env, args)
	case "delete-user":
		return runDeleteUser(ctx, client, env, args)
	case "stats":
		return runStats(ctx, client, env, args)
	case "exclude-from-stats":
		return runExcludeFromStats(ctx, client, env, args)
	case "include-in-stats":
		return runIncludeInStats(ctx, client, env, args)
	case "list-excluded-domains":
		return runListExcludedDomains(ctx, client, env, args)
	case "add-excluded-domain":
		return runAddExcludedDomain(ctx, client, env, args)
	case "remove-excluded-domain":
		return runRemoveExcludedDomain(ctx, client, env, args)
	case "hide-address":
		return runHideAddress(ctx, client, env, args)
	case "list-hidden-addresses":
		return runListHiddenAddresses(ctx, client, env, args)
	case "unhide-address":
		return runUnhideAddress(ctx, client, env, args)
	default:
		fmt.Fprintf(env.Err, "Unknown command: %s\n", args.Command)
		fmt.Fprintln(env.Err, "Run 'tc help' for a list of commands.")
		return exitUsage
	}
}

// optionalPtr lifts a GetOptional result into the *string LoadConfig expects:
// nil when absent so the file value wins, a pointer (even to "") when present.
func optionalPtr(value string, present bool) *string {
	if !present {
		return nil
	}
	return &value
}
