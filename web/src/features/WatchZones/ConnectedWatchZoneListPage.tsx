import { useMemo } from 'react';
import { useApiClient } from '../../api/useApiClient';
import { useProfileRepository } from '../../auth/profile-context';
import { useFetchData } from '../../hooks/useFetchData';
import { ApiWatchZoneRepository } from './ApiWatchZoneRepository';
import { ApiWorkTagCatalog } from './ApiWorkTagCatalog';
import { WatchZoneListPage } from './WatchZoneListPage';

export function ConnectedWatchZoneListPage() {
  const client = useApiClient();
  const repository = useMemo(() => new ApiWatchZoneRepository(client), [client]);
  const workTagCatalog = useMemo(() => new ApiWorkTagCatalog(client), [client]);

  const profileRepository = useProfileRepository();
  const { data: profile } = useFetchData(
    () => profileRepository.fetchProfile(),
    [profileRepository],
  );

  return (
    <WatchZoneListPage
      repository={repository}
      workTagCatalog={workTagCatalog}
      tier={profile?.tier}
    />
  );
}
