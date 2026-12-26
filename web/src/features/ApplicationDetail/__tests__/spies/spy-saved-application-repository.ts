import type { SavedApplicationRepository } from '../../../../domain/ports/saved-application-repository';
import type {
  ApplicationUid,
  PlanningApplication,
  SavedApplication,
} from '../../../../domain/types';

export class SpySavedApplicationRepository implements SavedApplicationRepository {
  listSavedResult: readonly SavedApplication[] = [];
  listSavedError: Error | null = null;

  saveCalls: PlanningApplication[] = [];
  saveError: Error | null = null;

  removeCalls: ApplicationUid[] = [];

  async listSaved(): Promise<readonly SavedApplication[]> {
    if (this.listSavedError) {
      throw this.listSavedError;
    }
    return this.listSavedResult;
  }

  async save(application: PlanningApplication): Promise<void> {
    this.saveCalls.push(application);
    if (this.saveError) {
      throw this.saveError;
    }
  }

  async remove(uid: ApplicationUid): Promise<void> {
    this.removeCalls.push(uid);
  }
}
