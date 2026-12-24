# API contract files

The Go, Android and iOS tests read these files, so that a change on one side fails the others.

## Files

- `routes.json`: every `/v1/` route except `/v1/admin/` and `/v1/webhooks/`.
  - `method`, `path`: the server's mux pattern.
  - `clients`: any of `ios`, `android`, `web`. An empty list needs a `reason`.
  - `contracts` (optional): `name` of a golden and the `clients` (`ios`, `android`) whose tests must cover it.
- `<name>.request.json`: the body a client sends. The literal `null` means the client sends no body at all.
- `<name>.response.json`: the body the server returns.

A contract has a request, a response or both.

## Client tests

For each contract that lists your client:

- Request: build the domain input from the golden's values, run the real repository, and compare the sent body with the golden as JSON. Keys must match exactly: a missing or extra key fails. Compare numbers by value, not by their text (`1500.0` and `1500` are equal). Also assert the method and path.
- `null` request: assert that the request has no body.
- `saved-application-save-legacy`: the server reads only `name`, `uid` and `areaId`. `lastDifferent` is the time of sending, so assert that it is present and do not compare its value.
- Response: serve the golden from the fake transport and assert every domain value. A golden key that the client does not read belongs in an explicit ignore list.

Fail if `routes.json` lists a contract for your client that no test covers.

## Go tests

`go test ./cmd/api -run Contract` checks that:

- the router registers exactly the routes in `routes.json`;
- each request golden stores the golden's values through the real handler;
- each response golden equals what the real handler returns.

`GET /v1/applications/search` is written but not mounted, so it is not in `routes.json`. The test fails when it is mounted again.

## When you change the API

- New route: add it to `routes.json` and name its clients.
- Changed response: run `go test ./cmd/api -run Contract -update`, read the diff, then update the client that uses it. Set every new optional field in the Go fixture first.
- Changed request: edit the request golden by hand, then the Go fixture and each listed client.
