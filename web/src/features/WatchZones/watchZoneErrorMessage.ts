import { ApiRequestError } from '../../api/client';
import { extractErrorMessage } from '../../utils/extractErrorMessage';

export const MISSING_BOUNDARY_ERROR =
  'Draw a shape with at least 3 points, then close it by clicking the first point again.';

const OUT_OF_DATE_WORK_TYPES =
  'Those types of work are out of date. Open Types of work and pick again.';

const MESSAGES_BY_CODE: Readonly<Record<string, string>> = {
  zone_name_taken: 'You already have a watch zone with that name. Pick a different one.',
  boundary_requires_paid_tier:
    'Drawing your own shape needs a paid plan. Use a circle instead, or upgrade.',
  boundary_invalid: 'That shape is not valid. Redraw it so its edges do not cross.',
  boundary_too_large: 'That shape is too big for your plan. Draw a smaller area.',
  work_tag_invalid: OUT_OF_DATE_WORK_TYPES,
  work_tag_group_invalid: OUT_OF_DATE_WORK_TYPES,
};

export function watchZoneErrorMessage(err: unknown): string {
  if (err instanceof ApiRequestError && err.code !== undefined) {
    const mapped = MESSAGES_BY_CODE[err.code];
    if (mapped) return mapped;
  }
  return extractErrorMessage(err);
}
