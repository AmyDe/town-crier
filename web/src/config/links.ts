/**
 * Public download link for the iOS app.
 *
 * Points at the live App Store listing. Every download CTA reads from here,
 * so swapping this single value updates them all.
 */
export const APP_DOWNLOAD_URL =
  'https://apps.apple.com/gb/app/town-crier-planning-alerts/id6764095657';

/**
 * Numeric App Store id for the iOS app — the tail of {@link APP_DOWNLOAD_URL}.
 * Feeds the Apple Smart App Banner meta tag in `index.html`.
 */
export const APPLE_APP_ID = '6764095657';

/**
 * App Store Connect provider token (`pt`). Apple silently drops a `ct`
 * campaign from App Analytics unless the link also carries this token.
 */
export const APP_STORE_PROVIDER_TOKEN = '128810278';

/**
 * Returns {@link APP_DOWNLOAD_URL} tagged with the provider token, the
 * URI-encoded `campaign` as `ct`, and `mt=8` (Apple's software-app media type).
 */
export function appStoreUrl(campaign: string): string {
  return `${APP_DOWNLOAD_URL}?pt=${APP_STORE_PROVIDER_TOKEN}&ct=${encodeURIComponent(campaign)}&mt=8`;
}
