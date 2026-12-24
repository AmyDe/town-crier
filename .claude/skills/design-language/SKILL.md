---
name: design-language
description: "Town Crier cross-platform design system — colors, typography, spacing, components, and theming (light, dark, OLED dark). MUST consult this skill before creating or modifying ANY UI code across iOS, Android, or web. Trigger whenever: building SwiftUI views, defining colors or themes, creating UI components, laying out screens, choosing typography or spacing, implementing dark mode, designing new features, reviewing UI code, or discussing visual design. Also trigger when the user mentions look and feel, branding, design tokens, theming, color palette, or visual consistency. Do NOT use for backend API code, infrastructure, CI/CD, or non-visual architecture decisions."
---

# Town Crier Design Language

## Design Philosophy

Town Crier presents complex planning data to a broad audience — residents, community groups, and property professionals. The design must make that data feel approachable without dumbing it down. Three principles guide every decision:

1. **Calm clarity.** A neutral canvas with generous white space lets content breathe. Each screen has one hero element (a map, a status badge, an application summary) that the eye lands on instantly. Supporting detail is available but subordinate — progressive disclosure, not information overload.

2. **Purposeful color.** Color is never decorative. It communicates: application status (approved, refused, pending), interactive affordances (tappable elements), and brand identity (the warm amber accent). Outside of those roles, the interface stays neutral.

3. **Trustworthy warmth.** The app deals with property and planning — topics that feel bureaucratic. The design counters that with rounded shapes, friendly typography weight, and warm neutral tones. It should feel like a helpful neighbour who happens to know planning law, not a government portal.

These principles are inspired by the design approaches of Monzo (warm brand color on a clean canvas, card-based progressive disclosure), Apple Podcasts (content-forward layouts, strong typographic hierarchy, restrained chrome), and Ivy (generous white space, single hero metric per screen, data made simple).

## Theme Modes

iOS and Android offer four appearance choices: System, Light, Dark and OLED Dark. All UI code must respect the active theme. Never hard-code colours.

| Choice | Background | Behaviour |
|------|-----------|------|
| **System** | Follows the device | Default. Light or Dark, never OLED |
| **Light** | Warm off-white canvas | Always light |
| **Dark** | Charcoal surfaces | Always dark |
| **OLED Dark** | True black (#000000) | Always dark, with the OLED values |

Web offers light and dark only.

## Color System

Colors are defined as semantic tokens, not raw values. Every color has a light, dark, and OLED dark variant. Code should reference tokens (e.g., `Color.tcBackground`) and never use hex literals in views.

For the full token table with hex values and usage notes, read `references/tokens.md`.

### Semantic Palette Overview

**Brand**
- `tcAmber` — Primary accent. Used for CTAs, selected states, key interactive elements. A warm gold that evokes town crier bells and announcements.
- `tcAmberMuted` — Lower-emphasis accent. Used for secondary buttons, subtle highlights, tags, upsell cards. iOS uses 12% alpha in every mode; Android and web use 15% in dark and OLED.

**Surfaces**
- `tcBackground` — Page-level background. Warm off-white (light), charcoal (dark), pure black (OLED).
- `tcSurface` — Card and component background. White (light), elevated charcoal (dark), near-black (OLED).
- `tcSurfaceElevated` — Modals, bottom sheets, popovers. Slightly elevated above `tcSurface`.

**Text**
- `tcTextPrimary` — Body text, headings. Near-black with warm undertone (light), off-white (dark/OLED).
- `tcTextSecondary` — Captions, metadata, timestamps. Medium grey, legible but recessed.
- `tcTextTertiary` — Placeholder text, disabled labels. Light grey.
- `tcTextOnAccent` — Text rendered on `tcAmber` backgrounds. Must pass WCAG AA contrast.

**Status** (the PlanIt vocabulary; labels are what users see)

| Token | Wire status | Label | Colour |
|---|---|---|---|
| `tcStatusPending` | `Undecided` | Pending | Amber/orange |
| `tcStatusPermitted` | `Permitted` | Granted | Green |
| `tcStatusConditions` | `Conditions` | Granted with conditions | Orange |
| `tcStatusRejected` | `Rejected` | Refused | Red |
| `tcStatusWithdrawn` | `Withdrawn` | Withdrawn | Grey |
| `tcStatusAppealed` | `Appealed` | Appealed | Purple |

`Unresolved`, `Referred`, `Not Available` and unknown statuses use `tcTextTertiary` on iOS and Android (web colours some of them differently).

**Utility**
- `tcBorder` — Subtle dividers and card outlines.
- `tcBorderFocused` — Focus rings and active input borders. Uses `tcAmber`.
- `tcOverlay` — Semi-transparent scrim behind modals and bottom sheets. iOS uses 40% black in every mode; Android and web use 50% in dark and OLED.

### Accessibility Requirements

- Aim for **WCAG AA** (4.5:1 for body text, 3:1 for large text and UI components).
- Some shared tokens fall short in light mode (`tcTextTertiary`, `tcStatusPending` at small sizes, and `tcAmber`, `tcStatusConditions` and `tcStatusWithdrawn` on `tcBackground`), and `tcTextTertiary` also in dark. Don't use `tcTextTertiary` for new text that must be read. Changing a token value is a cross-platform decision.
- Status colours must not be the sole indicator: always pair with an icon or label.

## Typography

All four surfaces — iOS, Android, web, and the digest email — use one sans-serif family for every role, including headings. A display-serif treatment (Fraunces) shipped briefly with the Public Notice rebrand (GH#857) and was removed everywhere on 2026-07-10 after TestFlight tester feedback favoured the clarity and consistency of a single typeface (GH#912). Don't reintroduce a second font family without raising that as a design decision again.

### iOS
Use **SF Pro** (the system font) via SwiftUI's `.system()` modifier. This ensures Dynamic Type support, proper optical sizing, and platform consistency. The three display roles (`displayLarge`, `displaySmall`, `headline`) build on a Dynamic Type text style with a `.weight()` override rather than a fixed point size, so accessibility scaling is never broken.

### Android
Use **Inter**, bundled as static weights. Every Material 3 role uses `InterFontFamily`. Sizes stay at the Material 3 defaults, in sp.

### Web
Use **Inter**, self-hosted, via the `--tc-font-family` / `--tc-font-display` custom properties — both hold the same sans stack.

### Email (digest)
The digest is inline-styled HTML with no webfonts (email clients can't load them). Headline and body share one system-sans stack; a separate monospace stack covers references and dates.

### Type Scale

The scale uses a consistent set of semantic roles. Sizes are specified as iOS Dynamic Type styles — these automatically scale with the user's accessibility settings. Android and web map the same roles onto their own type systems (see `references/tokens.md` for the full per-platform mapping).

| Token | iOS Style | Weight | Usage |
|-------|----------|--------|-------|
| `tcDisplayLarge` | `.largeTitle` | Semibold | Screen titles, hero numbers |
| `tcDisplaySmall` | `.title2` | Semibold | Section headers |
| `tcHeadline` | `.headline` | Semibold | Card titles, list row primary text |
| `tcBody` | `.body` | Regular | Body text, descriptions |
| `tcBodyEmphasis` | `.body` | Semibold | Inline emphasis, key values |
| `tcCaption` | `.caption` | Regular | Timestamps, metadata, secondary info |
| `tcCaptionEmphasis` | `.caption` | Medium | Status labels, badges |
| `tcMono` | `.caption`, monospaced design | Regular | Planning references, dates, distances |
| `tcMonoEmphasis` | `.caption`, monospaced design | Medium | Emphasised mono metadata (e.g. the reference on the detail screen). No Android equivalent |

Never use `.font(.system(size:))` with a numeric point size — this creates text that ignores the user's accessibility settings. Every piece of text, including icons used as decorative elements and placeholder labels, must use a Dynamic Type text style (`.largeTitle`, `.title`, `.headline`, `.body`, `.caption`, etc.). If you need a large decorative icon, use `.font(.system(.largeTitle))` or `.imageScale(.large)` rather than a fixed point size.

### Typographic Hierarchy

Each screen should use at most 3 levels of the type scale. Hierarchy is achieved through weight contrast (semibold vs regular) and size contrast, not through color variation or decoration. Semibold for the hero element, regular for supporting text, caption for metadata.

## Spacing & Layout

### Spacing Scale

A 4pt base unit provides rhythm without being too rigid. All spacing, padding, and margins should use multiples of this base. Platform names for each token are in `references/tokens.md`.

| Token | Value | Usage |
|-------|-------|-------|
| `tcSpaceXS` | 4pt | Tight gaps — icon-to-label, inline elements |
| `tcSpaceSM` | 8pt | Compact padding — within dense components |
| `tcSpaceMD` | 16pt | Standard padding — card insets, list row padding |
| `tcSpaceLG` | 24pt | Section gaps — between card groups |
| `tcSpaceXL` | 32pt | Major sections — screen-level vertical rhythm |
| `tcSpaceXXL` | 48pt | Hero spacing — top of screen breathing room |

### Layout Principles

- **Content width:** Maximum 600pt content width on larger screens (iPad, future web). Centered with `tcSpaceMD` horizontal margins.
- **Card insets:** `tcSpaceMD` (16pt) on all sides.
- **List row height:** Minimum 44pt tap target (Apple HIG). Vertical padding of `tcSpaceSM` (8pt) above and below content.
- **Section spacing:** `tcSpaceLG` (24pt) between distinct content groups.
- **Safe areas:** Respect system safe areas. Never let text or controls sit under the notch, home indicator, or status bar. A full-bleed map may run under them, with its controls inset.

## Corner Radius

| Token | Value | Usage |
|-------|-------|-------|
| `tcRadiusSM` | 3pt | Small elements: status stamps, input fields, thumbnails |
| `tcRadiusMD` | 6pt | Cards, buttons, list groupings |
| `tcRadiusLG` | 12pt | Bottom sheets, modals, large cards |
| `tcRadiusFull` | Capsule | Filter chips only |

Corners are tight, like a printed notice. Full-bleed edges stay square.

## Component Patterns

### Masthead
The title of a top-level list screen (Applications, Saved, Watch Zones): uppercase, letter-spaced headline over a double rule (thick then thin) in `tcTextPrimary`. Show one visible title: the navigation bar keeps its title for accessibility but does not draw it.

### Cards (notice cards)
The container for planning application summaries and grouped information.

- Background: `tcSurface`
- Border: 1px `tcBorder`
- Top rule: 2px, `tcTextPrimary`, or `tcAmber` when the card is unread
- Corner radius: `tcRadiusMD`
- Padding: `tcSpaceMD` on all sides
- No drop shadow on iOS or Android. Web adds `--tc-shadow-card` in light mode.
- Cards should not be nested inside other cards.

### Status Badges
An outline "stamp", the only status badge.

- Shape: rounded rectangle, `tcRadiusSM`
- Fill: none
- Border: 1.5pt in the status colour
- Text: uppercase, letter-spaced, status colour, `tcCaptionEmphasis`
- Always include a status icon alongside the label (for colour-blind accessibility). `Conditions` has its own icon on iOS, distinct from `Permitted`.

### Filter Chips
Capsule. Selected: `tcAmber` fill, `tcTextOnAccent` text, no border. Unselected: `tcSurface` fill, `tcTextPrimary` text, 1px `tcBorder`.

### Buttons
The primary button is full width, `tcAmber` with `tcTextOnAccent` text, `tcBodyEmphasis`, `tcRadiusMD`.

- Minimum tap target: 44pt on iOS, 48dp on Android
- Disabled state on Android: 40% opacity

### Lists
Transaction-feed style lists (inspired by Monzo's activity feed) for planning application timelines.

- Row padding: `tcSpaceMD` horizontal, `tcSpaceSM` vertical
- Dividers: `tcBorder`, inset from the leading edge (aligned with text, not icons)
- Swipe actions: use platform-native swipe patterns

### Bottom Sheets
For filters, detail views, and secondary actions.

- Background: `tcSurfaceElevated`
- Corner radius: `tcRadiusLG` on top corners only
- Platform drag handle
- Scrim behind: `tcOverlay`

### Empty, Error and Loading States
- **Empty:** centred. Large icon in `tcTextTertiary`, `tcHeadline` title, centred `tcBody` description in `tcTextSecondary`, optional primary button.
- **Error:** same layout, with an icon for the error type, a title, a message and "Try Again" when the error is retryable. An error never renders as an empty state.
- **Loading:** shimmer skeletons shaped like the content.

## Iconography

- **iOS:** SF Symbols exclusively. They scale with Dynamic Type, support all rendering modes, and look native.
- **Android:** Material Icons (`androidx.compose.material.icons`).
- **Web:** inline SVG components.

Icon usage:
- Navigation and tab bar icons: medium weight, 24pt
- Inline with text: match the text weight visually
- Status indicators: always paired with a text label
- Decorative/empty state: light weight, larger sizes (32-48pt)

## Motion & Animation

Keep animations functional, not decorative. Motion should help the user understand spatial relationships and state changes.

- **Duration:** 250ms for most transitions (sheet presentations, tab switches). 150ms for micro-interactions (button press, toggle).
- **Easing:** Use platform-default spring animations on iOS (SwiftUI's `.spring()` or `.default`). Avoid linear easing — it feels mechanical.
- **What to animate:** Screen transitions, sheet presentations, status changes, loading states.
- **What NOT to animate:** Text changes, list reordering (unless the user initiated it), background color transitions between themes.

## Platform Implementation Notes

Colour tokens are generated from `design/tokens.json` by `scripts/design-tokens/generate.mjs` (ADR 0040). Never hand-edit a generated colour file, and never use a hex literal in a view. Token names are `tc`-prefixed on iOS (`Color.tcAmber`), `--tc-*` on web and `TcPalette` fields on Android. Read `references/tokens.md` for the values.

### iOS (SwiftUI)

Tokens live in the `town-crier-presentation` package under `Sources/DesignSystem/`: `Color.tc*`, `TCTypography`, `TCSpacing`, `TCCornerRadius`, and the shared components. `AppearanceStore` holds the choice under the `appearanceMode` key.

### Android (Jetpack Compose)

Tokens live in `presentation/.../designsystem/`: `TownCrierTheme` maps them onto a Material 3 `ColorScheme`, `TownCrierTheme.colors` holds those with no Material role, and `TownCrierSpacing` and `TownCrierRadius` hold the scales. Dynamic colour is off. Only some Material 3 roles are mapped, and an unmapped role renders in Material's default purple, so map any role you use. Existing screens do not all match the patterns above; GH#1584 lists the fixes.

### Web

CSS custom properties in `web/src/styles/tokens.css` (generated), themed by `data-theme`.
