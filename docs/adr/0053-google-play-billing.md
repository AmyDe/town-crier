# 0053. Sell Android subscriptions through Google Play on the subscription ledger

Date: 2026-12-29

## Status

Accepted

Design detail and acceptance criteria live in GitHub issue #1584, items B1 to B10 and appendix G. Where they differ from this record, this record describes the code. Google Play billing is built and switched off.

Extends [0052](0052-web-payments-stripe-and-subscription-ledger.md).

## Context

The Android app needs paid plans, and an app sold through Google Play has to take payment for them there. The per-source ledger from [ADR 0052](0052-web-payments-stripe-and-subscription-ledger.md) runs in `primary` in both environments, so Google can be one more source beside Apple and Stripe.

Google differs from the other two in ways that shape the design. It refunds any purchase the developer has not acknowledged within 3 days. A plan change issues a new purchase token. Its notifications say that something changed, not what the state now is.

## Decision

### Provider

- The Play Developer API directly, through a small hand-written REST client in `internal/playbilling`. No Google client library: a handful of calls do not justify one. No RevenueCat, for the reasons in ADR 0052.

### Ledger

- Two sources, one per product type: `google` for subscriptions and `google_lifetime` for the one-off purchase.

| Play product | Base plan | Ledger product id |
|---|---|---|
| `uk.towncrierapp.personal` | `monthly` | `play_personal_monthly` |
| `uk.towncrierapp.pro` | `monthly` | `play_pro_monthly` |
| `uk.towncrierapp.pro` | `annual` | `play_pro_annual` |
| `uk.towncrierapp.pro.lifetime` | none | `play_pro_lifetime` |

- The ledger ids differ from the Play ids because other code reads `uk.towncrierapp.` as Apple.
- The purchase token is the external id. Order ids are not used: renewals change them and promo codes have none.
- **Linked tokens.** An upgrade, downgrade or early resubscribe gets a new token that names the old one. The new grant is written and the old one expired, but only once the new purchase gives access, so a pending upgrade does not end the plan in use. If another user holds the old token, their grant is expired too.
- On hold and paused are stored as `expired` with auto-renew still on: no access, but it may come back.
- A `google` subscription keeps access for 24 hours past its period end, as a Stripe one does, so a late renewal message does not cut off a paying user.

### Whose purchase it is

The app passes the user's `appAccountToken`, the random id already used for Apple, to Google as the obfuscated account id. The server takes the first match from: the holder of the token, the user with that account id, the holder of the linked token, the user and then the token named by an expired purchase, and last the signed-in caller. The webhook has no caller. A purchase with no owner is not acknowledged, so Google refunds it unless someone claims it.

### Verify

`POST /v1/subscriptions/verify-play` takes 1 to 10 purchases and serves both buying and restoring. Every purchase is attempted before the answer is chosen.

| Answer | When |
|---|---|
| 200 | At least one purchase is the caller's. Each item is `active`, `pending`, `inactive` or `claimed` |
| 400 `malformed_request` | The body is not valid |
| 400 `invalid_purchase` | None can be used: unknown to Google, not our product, or a test purchase where those are refused |
| 404 `user_not_found` | The caller has no profile |
| 409 `transaction_already_claimed` | None is the caller's and at least one is another account's. It is still applied for its real owner |
| 503 `store_unavailable` | A call to Google failed. What succeeded stays committed and the app retries |
| 503 `billing_unavailable` | Google Play billing is off |

### Acknowledgement

Only the server acknowledges, after the ledger commit. The app never acknowledges or consumes a purchase. If the call to Google fails, verify still answers 200 with `acknowledged: false`, and three things retry it: the app sending the purchase again, Pub/Sub redelivering, and `play-reconcile`, which rechecks live and held purchases for 4 days.

### Notifications

- Google publishes to a Pub/Sub topic, which pushes to `POST /v1/webhooks/googleplay`.
- A message is only a signal. The handler fetches the current state from Google and records the message id last, so late, repeated and out-of-order messages are harmless.
- The push carries a Google-signed OIDC token. The handler checks the signature, issuer, expiry, audience (the full webhook URL) and the verified email of our push service account. The email matters because any Google Cloud customer can get a token with our audience.
- A message that no retry can fix is recorded, alerted once and answered 204. A failure answers 500 and Pub/Sub sends it again.
- `scripts/play-pubsub-setup.sh` creates the topic and subscription, not Pulumi, so CI needs no Google Cloud login. The subscription never expires, because the default deletes one that is idle for 31 days. There is no dead letter topic, because reconcile repairs a lost message.
- The Pub/Sub service agent may sign tokens as the push account and no other, which [Google requires](https://docs.cloud.google.com/pubsub/docs/authenticate-push-subscriptions).

### Overlap

Covering means that a grant gives access and either renews by itself or is lifetime.

| The user has | What happens |
|---|---|
| A covering Google purchase, then opens web checkout | 409 `already_subscribed` |
| A Stripe subscription and a covering Google purchase | With Stripe on, that subscription is cancelled and the unused part refunded, as for Apple |
| A Google lifetime and their own Google subscription | Renewal is stopped. No refund, and access runs to the period end |
| A covering Apple purchase and a covering Google one | Owner alert, once |
| A Stripe lifetime and a covering Google purchase | Owner alert, once |
| Two Google lifetimes | Owner alert, once |

The server never refunds a Google purchase, an Apple purchase or a Stripe lifetime for an overlap. The owner decides those by hand. Google allows a trial per Google Account and we cannot refuse it, but it counts as the one trial that web checkout allows.

### Test purchases

A licence tester pays nothing, so accepting one in prod would give Pro away. They are refused unless `PLAY_ALLOW_TEST_PURCHASES` is set, which is for dev, and Pulumi refuses to deploy it to prod. A refused one raises no alert and is not acknowledged.

### Reconcile

`play-reconcile` runs every 6 hours, at no more than 5 Google requests a second. It:

1. rereads live and held subscriptions within 48 hours of their period end or past it, and purchases from the last 4 days
2. reads Google's voided purchases for the last 30 days
3. settles overlaps that are still open.

For a voided subscription Google's current state decides, because the entry may be about one old order. A voided lifetime is revoked. A refund for lack of acknowledgement also alerts the owner, because that one is our fault.

**A failed lookup never removes access.** Only a state that Google reports, or its voided list, does. If Google says it does not know a token, a grant that gives access is left alone and the owner is alerted. One that gives none stops being marked as renewing.

### Erasure

Account erasure cancels every Google subscription that can still charge, without refund and so that it cannot be restored, before the ledger rows are deleted. It uses the Play credentials whether or not Play billing is on. If they are missing, erasure fails for a user who needs them and does nothing for everyone else.

### What off means

Play billing is on only with `PLAY_BILLING_ENABLED` and the ledger in `primary`. It does not need Stripe. Otherwise verify and the webhook answer `503 billing_unavailable`, `GET /v1/billing/status` leaves out `playAvailable`, and `play-reconcile` logs a line and exits 0.

### Separate Google logins

Each login does one job, so a leaked or revoked key affects only that job:

| Login | Job | Where |
|---|---|---|
| Billing service account | Read, acknowledge and cancel purchases | GitHub secret `PLAY_BILLING_SERVICE_ACCOUNT_JSON`, one per environment |
| Release service account | Upload Android builds | GitHub secret `PLAY_SERVICE_ACCOUNT_JSON`, used only by `cd-android-play` |
| Firebase service account | Send Android push notifications | GitHub secret `FCM_SERVICE_ACCOUNT_JSON`, one for both environments |
| Push service account | Identify Pub/Sub to the webhook | No key. Its email is the Pulumi config `playRtdnServiceAccount` |

The API and the jobs read the billing key as `PLAY_SERVICE_ACCOUNT_JSON`, the same name as the release secret in GitHub. They are different keys.

## Consequences

Easier:

- Android users can pay in the app and get the tier on every platform.
- A lost notification costs hours, not a customer: verify, redelivery and reconcile all lead to the same state.

Harder:

- Three payment providers to support, and a Google Cloud project to look after.
- **Rollback after the first Play sale is not a plain config change.** With Play off, or the ledger out of `primary`, Google keeps charging, renewals are not applied and access lapses 24 hours after the period end. New purchases are refunded after 3 days. Pub/Sub keeps messages for 7 days, and reconcile rereads known subscriptions when Play is back on, so a short switch-off repairs itself. Outside `primary` the old writers can also overwrite a Play subscriber's row.
- **An image from before this change still honours Google grants, with gaps.** They lose the 24 hours. The next ledger write drops auto-renew from the `users` row. Web checkout no longer refuses a Google subscriber. Stats count them as comped. The webhook answers 401, which Pub/Sub retries, and the `play-reconcile` job fails on a mode it does not know. Worst, erasing an account deletes the grant without cancelling at Google, so the user keeps being charged. Cancel those by hand in Play Console.
- To stop new sales only, deactivate the products in Play Console and leave the server on.
- The migration rolls forward only in practice. Its `Down` keeps Google rows but stops new ones.
- Once there are sales, the billing key and package name must stay configured, for erasure.
- With Play off in prod, each notification answers 503 and sets off the webhook failure alert.

Known limits:

- A notification cannot tell a chargeback from a refund. The grant is revoked at once, and only `play-reconcile` corrects the reason to `dispute`.
- Google's chargeback questions raise an owner alert. Nothing is sent to Google.
- Google's codes for unknown and expired tokens are not verified. The code reads 404 and 410 as unknown. Check on dev before prod goes on.
- A late message for an erased user is kept as a `no_user` event that holds the purchase token, as is already accepted for Apple.
- An Apple purchase made after a Google one is noticed by the next Google event or `play-reconcile` run, not at once.
- `play-reconcile` is not in the daily job absence alert. Add it when prod goes on.
