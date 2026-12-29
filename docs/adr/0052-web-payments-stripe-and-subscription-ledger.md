# 0052. Sell web subscriptions through Stripe on a per-source subscription ledger

Date: 2026-12-23

## Status

Accepted

Design detail and acceptance criteria live in GitHub issue #1332, including its later amendments. Web payments are built and switched off.

Supersedes [memo 0004](../memo/0004-web-subscription-billing.md). Amends [0010](0010-subscription-entitlement-flow.md) and [0022](0022-offer-codes-for-subscription-grants.md).

Extended 2026-12-29 by [0053](0053-google-play-billing.md), which adds Google Play as a ledger source.

## Context

All subscription revenue came through Apple In-App Purchase. That left out people who work at a desk, Android users and firms that pay for staff.

The `users` row held one subscription slot, and every source overwrote it. A late Apple `REFUND` for an old transaction could remove access paid for some other way. With two payment sources, overlap, re-subscription and late webhooks are normal events.

[ADR 0010](0010-subscription-entitlement-flow.md) made the App Store the one paid path, and [ADR 0022](0022-offer-codes-for-subscription-grants.md) wrote offer codes into the same slot.

## Decision

### Payment provider

- Stripe directly, through Checkout and the Customer Portal. No RevenueCat: the Apple verify, webhook and reconcile code already exists and works. No merchant of record: the business is UK only and below the VAT threshold, so one adds cost for no benefit.
- UK cards only, because EU consumer sales need VAT from the first sale. The code checks the card country after checkout. Any other country, or none, cancels the subscription and refunds in full.

### Ledger

- One row in `subscription_grants` per grant per source, unique on source and external id. A source changes only its own row, and a grant never changes owner. `subscription_events` is the append-only audit trail.
- The `users` subscription columns are a cache of the grants. Subscription and lifetime keep separate columns, so one can end without removing the other.
- One read path, `UserProfile.EffectiveTier`. No entitlement gate changes.

### Rollout modes

`SUBSCRIPTION_LEDGER_MODE` has three values.

| Mode | Who writes the `users` row | What the ledger does |
|------|----------------------------|----------------------|
| `off` | The old writers | Nothing is written by them |
| `shadow` | The old writers | Records grants and events, and compares them with the row |
| `primary` | The ledger | Writes grant, event and cache in one transaction and bumps `users.version` |

Auth0 tier sync and owner notifications run after the commit. On a user's first `primary` write, access that the row gives and the ledger lacks (one the backfill missed) is first recorded as a grant.

Going from `primary` back to `shadow` or `off` is a config change with no data repair, because the cache is already in the shape the old writers use. This holds until there are web sales (see Consequences).

### Stripe handling

- Stripe needs `primary` and `STRIPE_ENABLED`. Otherwise checkout, portal and webhook answer `503 billing_unavailable`, and the web shows no billing controls.
- A webhook is only a signal. The handler fetches the current object from Stripe, so late, duplicate and out-of-order events are harmless.
- Every refund, cancel, customer create and checkout create carries a deterministic idempotency key.
- Checkout answers `409 already_subscribed` when a grant gives access and either renews by itself or is lifetime. Offer-code and admin grants do not block.
- **Overlap.** When an Apple grant passes that same test, the user's Stripe subscription is cancelled and the unused part refunded. A cancelled Apple subscription still inside its period may sit alongside a new web one. The issue's original rule, any active Apple grant, would have refunded that legitimate purchase.
- A Stripe lifetime purchase ends a Stripe subscription the same way. A Stripe lifetime is never refunded for an Apple overlap; the owner is told.
- The cancellation carries a marker comment, and the grant stays live until the refund is made, so any retry can finish it. The amount comes from Stripe's `ended_at`, less refunds already made. A daily `stripe-reconcile` job retries, and refetches subscriptions near their period end.
- If two checkouts are both completed, the oldest renewing subscription in good standing is kept and the other refunded and cancelled. A second lifetime purchase is refunded.
- Trials: 7 days on Personal and Pro subscriptions, none on lifetime. The web gives one only if no grant of the user, from any source, ever had a trial. The App Store applies its own eligibility rules.
- Failed payments: the grant is in grace for 7 days from the start of the unpaid period.
- A dispute revokes every Stripe grant and cancels the subscription, with no refund.
- A full refund of a lifetime purchase (`charge.refunded`) revokes that grant. A partial refund keeps it. Subscription refunds are paired with a cancel, which the subscription events handle.
- The webhook endpoint subscribes to `checkout.session.completed`, `customer.subscription.created`, `customer.subscription.updated`, `customer.subscription.deleted`, `charge.dispute.created` and `charge.refunded`.

### Erasure

Account erasure cancels live Stripe subscriptions without refund, deletes the Stripe customer, then deletes the ledger rows, all before the profile delete, so a failure can be retried. Stripe keeps its payment records under its own legal duty. Town Crier keeps no copy.

### Delivery

The code merges inert: no stack changes mode and Stripe stays disabled. `off` and `shadow` write the same `users` values as before. Each later step is its own config PR:

1. **Each environment to `shadow`:** run the ledger backfill, merge the config, run the backfill again to catch writes in between.
2. **Dev to `primary` with Stripe on:** first create the sandbox prices, secrets, portal settings and webhook endpoint. A sandbox checkout must then prove that the card country, the invoice line period and the cancellation comment arrive as expected. So far they are tested against stubs only.
3. **Prod to `primary`:** only after at least 7 days of `shadow` with zero unexplained `shadow_mismatch` events. A failed shadow write is only logged ("subscription ledger shadow write failed"), so check for those too, and run the backfill once more in `shadow` just before the switch: it records an offer code or admin grant that such a failure missed. In `primary` neither the backfill nor the first write can, because once a user has grants, only a missing Apple transaction can be told apart from a cached web subscription. Soak for 2 days.
4. **Stripe on in prod:** only after the Terms and Privacy Policy cover web payments, the live Stripe setup is done and the public pricing copy is updated.

## Consequences

Easier:

- People can pay on the web and get the tier on every platform.
- One source can no longer remove access paid for through another.
- "I paid but I have no access" has an answer in the audit table.

Harder:

- Two payment providers to support.
- **Rollback after the first web sale is not a plain config change.** Outside `primary`, or with Stripe disabled, the webhook answers 503, reconcile does nothing and the web hides the portal button. Stripe keeps charging, renewals are not applied, so access lapses, and after Stripe stops retrying the events are lost. The old writers can also overwrite a web subscriber's row. Fix forward, or plan for the web subscribers before switching.
- In `off` the ledger goes stale. Return to `shadow`, run the backfill and pass the same checks before `primary` again. The backfill does not correct grants that live events wrote.
- Once there are sales, the Stripe secret key must stay configured: erasing a user with a Stripe customer fails without it.

Known limits:

- The `users` row caches only the winning grant. When it ends while a lower grant still gives access, the user can read as Free until the daily sweep or their next billing event.
- A lifetime purchase refunded before its `checkout.session.completed` has been applied is still granted.
- A portal plan change that invoices proration at once leaves a later overlap refund covering only that latest invoice.
- Erasure does not expire open Checkout sessions. A later payment on one raises a `no_user` alert for the owner to handle.
- `customer.subscription.created` can arrive before `checkout.session.completed`, so a non-UK card can have access for a short time.
