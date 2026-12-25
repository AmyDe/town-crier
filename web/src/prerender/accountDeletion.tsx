import { renderToString } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import {
  ACCOUNT_DELETION_TITLE,
  AccountDeletionPage,
} from '../features/AccountDeletion/AccountDeletionPage';
import type { PageMetadata } from './pageMetadata';

export { applyPageMetadata } from './pageMetadata';

const DESCRIPTION =
  'How to delete your Town Crier account in the app or on the web, what we delete and what we keep.';
const PAGE_URL = 'https://towncrierapp.uk/account-deletion';

/** The account deletion page markup and page metadata. */
export function renderAccountDeletion(): PageMetadata & { html: string } {
  const html = renderToString(
    <MemoryRouter initialEntries={['/account-deletion']}>
      <AccountDeletionPage />
    </MemoryRouter>,
  );

  return { html, title: ACCOUNT_DELETION_TITLE, description: DESCRIPTION, url: PAGE_URL };
}
