import { preloadableLazy } from './preloadableLazy';

export const accountDeletionRoute = {
  path: '/account-deletion',
  ...preloadableLazy(() =>
    import('../features/AccountDeletion/AccountDeletionPage').then((m) => ({ default: m.AccountDeletionPage })),
  ),
};
