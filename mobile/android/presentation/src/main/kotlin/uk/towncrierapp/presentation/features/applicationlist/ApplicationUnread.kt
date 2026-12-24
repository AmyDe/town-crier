package uk.towncrierapp.presentation.features.applicationlist

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.NotificationStateRepository
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.auth.DomainError

/**
 * Keeps the read state of the list in [state]. Every server call here is best-effort: a failure changes
 * nothing on screen, and a later load reads the truth again.
 */
internal class ApplicationUnread(
    private val scope: CoroutineScope,
    private val repository: NotificationStateRepository,
    private val state: MutableStateFlow<ApplicationListUiState>,
) {
    private var countJob: Job? = null

    fun refreshGlobalCount() {
        countJob?.cancel()
        countJob =
            scope.launch {
                attempt {
                    val count = repository.state().totalUnreadCount
                    state.update { it.copy(globalUnreadCount = count) }
                }
            }
    }

    fun markAsRead(application: PlanningApplication) {
        if (application.latestUnreadEvent == null) return
        state.update { current ->
            current.copy(
                applications =
                    current.applications.map { row ->
                        if (row.id == application.id) row.copy(latestUnreadEvent = null) else row
                    },
                globalUnreadCount = (current.globalUnreadCount - 1).coerceAtLeast(0),
            )
        }
        scope.launch { attempt { repository.markRead(listOf(application.id)) } }
    }

    /** Calls [refetch] whether or not the server accepted. */
    fun markAllRead(refetch: () -> Unit) {
        // A count read before the server marks everything would bring the old number back.
        countJob?.cancel()
        scope.launch {
            attempt {
                repository.markAllRead()
                state.update { it.copy(globalUnreadCount = 0) }
            }
            refetch()
        }
    }

    @Suppress("SwallowedException") // See the class doc.
    private suspend fun attempt(call: suspend () -> Unit) {
        try {
            call()
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            // Best-effort.
        }
    }
}
