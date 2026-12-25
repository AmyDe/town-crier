package uk.towncrierapp.domain.anonymous

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow

class FakeAnonymousAreaRepository(
    initial: AnonymousArea? = null,
) : AnonymousAreaRepository {
    private val stored = MutableStateFlow(initial)

    val current: AnonymousArea? get() = stored.value

    override val area: Flow<AnonymousArea?> = stored

    override suspend fun save(area: AnonymousArea) {
        stored.value = area
    }

    override suspend fun clear() {
        stored.value = null
    }
}
