package uk.towncrierapp.domain.anonymous

import kotlinx.coroutines.flow.Flow

public interface AnonymousAreaRepository {
    /** The stored area, or `null` when there is none; emits again on every change. */
    public val area: Flow<AnonymousArea?>

    /** Replaces the stored area. */
    public suspend fun save(area: AnonymousArea)

    public suspend fun clear()
}
