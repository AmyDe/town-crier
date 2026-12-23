# Town Crier: Product Overview

## Naming Convention
-   **Product Name:** "Town Crier" (Two words, spaced, title case) - Used for all user-facing labels, documentation titles, and UI strings.
-   **Code & Filesystem:** `town-crier` (Lowercase, hyphenated) - Used for all directory names, filenames, repository names, and technical identifiers.

## Mission
Town Crier aims to empower citizens and community groups by providing transparent, real-time access to local planning data. We believe that staying informed about changes to the built environment should be effortless and accessible to everyone.

## The Problem
Local authority planning applications are often buried in difficult-to-navigate web portals or published in obscure public notices. Residents frequently only learn about significant local developments after the consultation period has closed, missing their opportunity to provide feedback.

## The Solution
Town Crier is a mobile-first application that monitors local authority planning registers and proactively notifies users of new applications in their areas of interest.

## Core Features
1.  **Watch Zones:** Users define areas of interest by entering a postcode and radius, receiving alerts for planning applications within that zone.
2.  **Push Notifications:** Instant alerts are sent to the user's iOS device as soon as a new planning application is detected within a watch zone.
3.  **Application Monitoring:** A central feed of all recent applications across followed authorities, with the ability to filter by status or date.
4.  **Detail Deep-Dive:** View key details of an application, including descriptions, locations, and direct links to the official council portal for formal comments.
5.  **Search:** Browse, filter, and full-text search across planning applications (capabilities vary by subscription tier).
6.  **Decision Alerts & Status Timeline:** Track the lifecycle of individual applications from submission through to decision.

## Data Coverage
Town Crier sources data from [PlanIt](https://www.planit.org.uk), which covers **417 UK Local Planning Authorities**. PlanIt is a free, unauthenticated API, keeping data costs at zero. See [ADR 0006](adr/0006-planit-primary-data-provider.md) for the data provider decision.

## Subscription Tiers

| | **Free** | **Personal** (£1.99/mo) | **Pro** (£4.99/mo) |
|---|---|---|---|
| Watch zones | 1 | 1 | Unlimited |
| Radius | 1 km | 5 km | 10 km |
| Notifications | 5 per month | Unlimited | Unlimited |
| Historical data | Forward-only | Instant backfill | Instant backfill |
| Search | Browse only | Browse + filter | Full-text search |

Pro is also sold yearly (£29.99) and as a one-off lifetime purchase (£69.99).

Plans are sold today in the iOS app through StoreKit 2, with a 7-day free trial on the Personal and Pro subscriptions. See [ADR 0010](adr/0010-subscription-entitlement-flow.md) for the App Store flow.

Web payments through Stripe (UK cards only) are built but not yet switched on, so nothing can be bought on the web today. Once on, a web purchase of any plan gives the same tier on every platform. See [ADR 0052](adr/0052-web-payments-stripe-and-subscription-ledger.md).

## Authentication
Users authenticate via [Auth0](https://auth0.com) (managed service), supporting username/password, passkeys, TOTP MFA, and Sign in with Apple — all on Auth0's free tier (25K MAU). See [ADR 0007](adr/0007-auth0-authentication.md).

## Target Audience
-   **Local Residents:** Who want to know what is being built in their neighborhood.
-   **Community Groups:** Coordinating responses to large-scale developments.
-   **Property Professionals:** Tracking market activity and competitor applications.

## High-Level Architecture
-   **Mobile:** Native iOS app (Swift) for a high-performance, notification-centric user experience.
-   **API:** .NET 10 backend running on Azure Container Apps, optimized for low-cost, serverless execution.
-   **Data:** Azure Cosmos DB (Serverless) with four containers — Applications, Users, WatchZones, and Notifications — partitioned for efficient single-partition reads. See [ADR 0008](adr/0008-cosmos-db-data-model.md).
-   **Ingestion:** An hourly worker job polls PlanIt, paced to the operator's published guidance (60 seconds between requests, a daily cap of 300 calls shared by prod and dev, and a User-Agent with a support contact). It re-reads each recent day of applications and decisions every night, so late records are still caught, and writes an event only for a new application or a decision. A dispatcher turns events into notifications, skipping anything more than 14 days old and holding pushes during quiet hours. See [ADR 0049](adr/0049-planit-day-window-polling-rebuild.md) and [POLLING.md](../POLLING.md).
-   **Infrastructure:** Pulumi (C#/.NET 10) managing Azure resources; GitHub Actions CI/CD with path-filtered workflows.
