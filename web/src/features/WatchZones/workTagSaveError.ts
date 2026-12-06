import { ApiRequestError } from '../../api/client';
import type { WorkTagCatalog } from '../../domain/types';
import { appStoreUrl } from '../../config/links';

export interface WorkTagEditOptions {
  readonly catalog: WorkTagCatalog | null;
  readonly reloadCatalog: (options: { bypassCache: boolean }) => unknown;
  /** Defaults to a full-page navigation. Injectable so tests need no real navigation. */
  readonly navigateToUrl?: (url: string) => void;
}

const REQUIRE_PRO_CODE = 'work_tags_require_pro';
const INVALID_CODES: readonly string[] = ['work_tag_invalid', 'work_tag_group_invalid'];

/**
 * Applies the side effects of a work tag rejection: a tier mismatch routes to
 * the App Store, a stale key refetches the catalog. Returns true when the
 * error was a tier mismatch and needs no inline message.
 */
export function handleWorkTagSaveError(err: unknown, options: WorkTagEditOptions | undefined): boolean {
  if (!(err instanceof ApiRequestError) || err.code === undefined) return false;

  if (err.code === REQUIRE_PRO_CODE) {
    const navigate = options?.navigateToUrl ?? ((url: string) => window.location.assign(url));
    navigate(appStoreUrl('web-watch-zone-work-tags'));
    return true;
  }
  if (INVALID_CODES.includes(err.code)) {
    options?.reloadCatalog({ bypassCache: true });
  }
  return false;
}
