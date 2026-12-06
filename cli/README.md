# tc — Town Crier admin CLI

A small Go CLI for Town Crier admin operations against the API's `/v1/admin/*`
endpoints. Authenticates with an `X-Admin-Key` header.

## Build

```bash
cd cli
go build -o tc ./cmd/tc
```

A static binary is produced with `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o tc ./cmd/tc`.

## Configuration

Settings are read from `~/.config/tc/config.json`:

```json
{ "url": "https://api.towncrierapp.uk", "apiKey": "sk-..." }
```

`--url` and `--api-key` override the file. Either source must supply both values.

The polling and read-path commands need both environments, under `environments`:

```json
{
  "url": "https://api.towncrierapp.uk", "apiKey": "sk-...",
  "environments": {
    "dev":  { "url": "https://<dev api host>", "apiKey": "<dev admin key>" },
    "prod": { "url": "https://api.towncrierapp.uk", "apiKey": "<prod admin key>" }
  }
}
```

## Commands

```
tc generate-offer-codes --count <N> --tier <Personal|Pro> --duration-days <D> --label <label> [--max-redemptions <M>]
tc list-offer-codes     [--label <term>]
tc grant-subscription   --email <email> --tier <Free|Personal|Pro>
tc list-users           [--search <term>] [--page-size <n>]
tc delete-user          --email <email> | --user-id <id> --yes
tc polling-status
tc polling-switch       --to <dev|prod|off> [--reason <text>] [--allow-missing true]
tc read-path-switch     --env <dev|prod> [--thin-sync <on|off>] [--thin-list <on|off>] [--thin-map <on|off>] [--reason <text>]
tc hide-address         (--authority <slug> --address <text> | --postcode <postcode> --number <number>) [--note <text>] [--yes]
tc list-hidden-addresses
tc unhide-address       --id <id> [--yes]
tc help
tc version
```

`generate-offer-codes` mints a batch of codes that all share one admin-facing
`--label` (required) and one redemption cap `--max-redemptions` (1-10,000,
default 1 — a single-use code is just the default). `list-offer-codes` renders
the code listing (label, tier, duration, redeemed x/N, created, last redeemed)
from `GET /v1/admin/offer-codes`, optionally filtered by a case-insensitive
`--label` substring; there is no pagination beyond the API's own limit.

`delete-user` actions a GDPR erasure request for someone who cannot sign in to
delete their own account. It refuses to run without `--yes`: without it, it
prints the target host and the user it would erase, sends no request and exits
1. With `--yes` it asks you to type the email (or user id) again, then calls
`POST /v1/admin/users/erase`, which runs the same cascade as `DELETE /v1/me`:
notifications, watch zones, saved applications, devices, notification state,
offer-code redemptions (anonymised), the profile and, last, the Auth0 user.
Email is not unique, so it erases every account with that email and prints each
user id. The email must match exactly; use `list-users --search` to find it.

If a step fails, it prints what it erased and the user id that did not finish.
`tc delete-user --user-id <id>` finishes that one: it runs the cascade even when
the profile is already gone, so it still removes the Auth0 user. Repeating it is
safe.

`hide-address` takes the applications at one address in one authority off the
public web pages; the apps still show them. Without `--yes` it only prints the
matching applications and their share URLs. An address that matches nothing
stores no rule and exits 1.

`hide-address --postcode <postcode> --number <number>` hides a property by
postcode and house number instead, in any authority and for applications that
arrive later. The number is `22` or `22A` (not a range, flat or house name; use
an address rule for those). `22` does not match `22A` or `122`, and `22A` also
matches `22 A`. The postcode matches the application's postcode field or the
address text. A postcode rule that matches nothing today is still stored with
`--yes`. Passing both sets of flags is a usage error.

`list-hidden-addresses` lists the rules (a postcode rule shows `-` for the
authority and `<number>, <POSTCODE>` as the address), and
`unhide-address --id <id> --yes` removes one; without `--yes` it only shows the
rule.

`grant-subscription`, `generate-offer-codes`, `delete-user`, `hide-address` and
`unhide-address` print `Target: <host>` to stderr before they send a request, so
you can see which API they will change. The target is the `url` in `~/.config/tc/config.json` unless
`--url` is passed.

Erasing the account does not cancel an App Store subscription; only the
subscriber can do that.

Only one environment may poll PlanIt at a time (see `POLLING.md`).
`polling-switch` turns the other environment off and reads it back, waits until
no request from it can land within 60 seconds of the target's first request
(up to 2 minutes), then turns the target on and reads it back. It prints the
state of both environments before and after, and on any failure it stops
before the target is turned on.

`read-path-switch` sets the thin-table switches of one environment through
`PUT /v1/admin/read-path`, changing only the switches named, then reads them
back and fails if they differ. With no switch flag it prints the current state.
It needs the `environments` block above.

Run `tc help` for full usage. Exit codes: `0` success, `1` usage/validation/config
error, `2` API/runtime error.

## Develop

```bash
cd cli
gofmt -l .
go vet ./...
go test ./...
```
