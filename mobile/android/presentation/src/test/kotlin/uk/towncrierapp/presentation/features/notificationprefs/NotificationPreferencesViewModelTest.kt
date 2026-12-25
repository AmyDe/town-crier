package uk.towncrierapp.presentation.features.notificationprefs

import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.ViewModelStore
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.isRetryable
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.domain.profile.aServerProfile
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.ScreenPhase
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class NotificationPreferencesViewModelTest {
    private fun aProfile(
        pushEnabled: Boolean = true,
        digestDay: DigestDay = DigestDay.MONDAY,
        emailDigestEnabled: Boolean = true,
        savedDecisionPush: Boolean = true,
        savedDecisionEmail: Boolean = true,
    ) = aServerProfile(
        pushEnabled = pushEnabled,
        digestDay = digestDay,
        emailDigestEnabled = emailDigestEnabled,
        savedDecisionPush = savedDecisionPush,
        savedDecisionEmail = savedDecisionEmail,
    )

    @Test
    fun `load populates fields from the fetched profile`() {
        val repository =
            FakeUserProfileRepository(
                fetchProfileResult =
                    Result.success(
                        aProfile(
                            digestDay = DigestDay.FRIDAY,
                            emailDigestEnabled = false,
                            savedDecisionPush = false,
                            savedDecisionEmail = true,
                        ),
                    ),
            )
        val viewModel = NotificationPreferencesViewModel(repository) { true }

        viewModel.load()

        val state = viewModel.uiState.value
        assertEquals(false, state.preferences?.savedDecisionPush)
        assertEquals(true, state.preferences?.savedDecisionEmail)
        assertEquals(false, state.preferences?.emailDigestEnabled)
        assertEquals(DigestDay.FRIDAY, state.preferences?.digestDay)
        assertEquals(ScreenPhase.Content, state.phase)
    }

    private val saved =
        aProfile(
            pushEnabled = false,
            digestDay = DigestDay.THURSDAY,
            emailDigestEnabled = false,
            savedDecisionPush = false,
            savedDecisionEmail = false,
        )

    private fun NotificationPreferencesViewModel.changeEverything() {
        setSavedDecisionPush(true)
        setSavedDecisionEmail(true)
        setEmailDigestEnabled(true)
        setDigestDay(DigestDay.FRIDAY)
    }

    @Test
    fun `nothing can be changed or sent before the saved preferences arrive`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
        val viewModel = NotificationPreferencesViewModel(repository) { true }

        viewModel.changeEverything()

        assertEquals(ScreenPhase.Loading, viewModel.uiState.value.phase)
        assertNull(viewModel.uiState.value.preferences)
        assertEquals(emptyList(), repository.updatePreferencesCalls)
    }

    @Test
    fun `a failed load shows the error, never defaults, and sends nothing`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.failure(DomainError.NetworkUnavailable))
        val viewModel = NotificationPreferencesViewModel(repository) { true }

        viewModel.load()
        viewModel.changeEverything()

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), viewModel.uiState.value.phase)
        assertNull(viewModel.uiState.value.preferences)
        assertEquals(emptyList(), repository.updatePreferencesCalls)
    }

    @Test
    fun `a missing profile is an error that can be retried, and sends nothing`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(null))
        val viewModel = NotificationPreferencesViewModel(repository) { true }

        viewModel.load()
        viewModel.changeEverything()

        val phase = assertIs<ScreenPhase.Failed>(viewModel.uiState.value.phase)
        assertTrue(phase.error.isRetryable)
        assertEquals(emptyList(), repository.updatePreferencesCalls)
    }

    @Test
    fun `a retry after a failed load keeps every saved value when one is changed`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.failure(DomainError.NetworkUnavailable))
        repository.updatePreferencesResult = Result.success(saved)
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        repository.fetchProfileResult = Result.success(saved)

        viewModel.load()
        viewModel.setSavedDecisionEmail(true)

        assertEquals(
            UserPreferences(
                pushEnabled = false,
                digestDay = DigestDay.THURSDAY,
                emailDigestEnabled = false,
                savedDecisionPush = false,
                savedDecisionEmail = true,
            ),
            repository.updatePreferencesCalls.single(),
        )
    }

    @Test
    fun `a reload waits for a change still being saved, so it cannot read the old value back`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
        repository.updatePreferencesResult = Result.success(saved.copy(savedDecisionEmail = true))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        val gate = CompletableDeferred<Unit>()
        repository.beforeUpdatePreferences = { gate.await() }
        viewModel.setSavedDecisionEmail(true)

        viewModel.load()
        viewModel.setSavedDecisionPush(true)

        assertEquals(1, repository.fetchProfileCalls.size)
        assertEquals(1, repository.updatePreferencesCalls.size)
        gate.complete(Unit)
        assertEquals(2, repository.fetchProfileCalls.size)
    }

    @Test
    fun `setSavedDecisionPush PATCHes the full five-field body and round-trips other fields`() {
        val initial =
            aProfile(
                pushEnabled = true,
                digestDay = DigestDay.FRIDAY,
                emailDigestEnabled = false,
                savedDecisionPush = true,
                savedDecisionEmail = true,
            )
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(initial))
        repository.updatePreferencesResult =
            Result.success(initial.copy(savedDecisionPush = false))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()

        viewModel.setSavedDecisionPush(false)

        assertEquals(1, repository.updatePreferencesCalls.size)
        assertEquals(
            UserPreferences(
                pushEnabled = true,
                digestDay = DigestDay.FRIDAY,
                emailDigestEnabled = false,
                savedDecisionPush = false,
                savedDecisionEmail = true,
            ),
            repository.updatePreferencesCalls.single(),
        )
        assertEquals(
            false,
            viewModel.uiState.value.preferences
                ?.savedDecisionPush,
        )
    }

    @Test
    fun `setSavedDecisionEmail PATCHes the full five-field body and round-trips other fields`() {
        val initial =
            aProfile(
                pushEnabled = false,
                digestDay = DigestDay.WEDNESDAY,
                emailDigestEnabled = true,
                savedDecisionPush = true,
                savedDecisionEmail = true,
            )
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(initial))
        repository.updatePreferencesResult = Result.success(initial.copy(savedDecisionEmail = false))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()

        viewModel.setSavedDecisionEmail(false)

        assertEquals(
            UserPreferences(
                pushEnabled = false,
                digestDay = DigestDay.WEDNESDAY,
                emailDigestEnabled = true,
                savedDecisionPush = true,
                savedDecisionEmail = false,
            ),
            repository.updatePreferencesCalls.single(),
        )
        assertEquals(
            false,
            viewModel.uiState.value.preferences
                ?.savedDecisionEmail,
        )
    }

    @Test
    fun `setEmailDigestEnabled PATCHes the full five-field body and round-trips other fields`() {
        val initial =
            aProfile(
                pushEnabled = true,
                digestDay = DigestDay.TUESDAY,
                emailDigestEnabled = true,
                savedDecisionPush = false,
                savedDecisionEmail = true,
            )
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(initial))
        repository.updatePreferencesResult = Result.success(initial.copy(emailDigestEnabled = false))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()

        viewModel.setEmailDigestEnabled(false)

        assertEquals(
            UserPreferences(
                pushEnabled = true,
                digestDay = DigestDay.TUESDAY,
                emailDigestEnabled = false,
                savedDecisionPush = false,
                savedDecisionEmail = true,
            ),
            repository.updatePreferencesCalls.single(),
        )
        assertEquals(
            false,
            viewModel.uiState.value.preferences
                ?.emailDigestEnabled,
        )
    }

    @Test
    fun `setDigestDay PATCHes the full five-field body and round-trips other fields`() {
        val initial =
            aProfile(
                pushEnabled = true,
                digestDay = DigestDay.MONDAY,
                emailDigestEnabled = true,
                savedDecisionPush = true,
                savedDecisionEmail = false,
            )
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(initial))
        repository.updatePreferencesResult = Result.success(initial.copy(digestDay = DigestDay.SATURDAY))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()

        viewModel.setDigestDay(DigestDay.SATURDAY)

        assertEquals(
            UserPreferences(
                pushEnabled = true,
                digestDay = DigestDay.SATURDAY,
                emailDigestEnabled = true,
                savedDecisionPush = true,
                savedDecisionEmail = false,
            ),
            repository.updatePreferencesCalls.single(),
        )
        assertEquals(
            DigestDay.SATURDAY,
            viewModel.uiState.value.preferences
                ?.digestDay,
        )
    }

    @Test
    fun `a failed PATCH rolls the toggle back to its prior value`() {
        val initial = aProfile(savedDecisionPush = true)
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(initial))
        repository.updatePreferencesResult = Result.failure(DomainError.NetworkUnavailable)
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()

        viewModel.setSavedDecisionPush(false)

        assertEquals(
            true,
            viewModel.uiState.value.preferences
                ?.savedDecisionPush,
        )
        assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.saveError)
    }

    @Test
    fun `the message of a failed save goes as soon as the next change is made`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
        repository.updatePreferencesResult = Result.failure(DomainError.NetworkUnavailable)
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        viewModel.setSavedDecisionPush(true)
        val gate = CompletableDeferred<Unit>()
        repository.beforeUpdatePreferences = { gate.await() }

        viewModel.setSavedDecisionPush(true)

        assertNull(viewModel.uiState.value.saveError)
    }

    @Test
    fun `a failed PATCH leaves the other three fields untouched`() {
        val initial =
            aProfile(digestDay = DigestDay.THURSDAY, emailDigestEnabled = false, savedDecisionEmail = false)
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(initial))
        repository.updatePreferencesResult = Result.failure(DomainError.NetworkUnavailable)
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()

        viewModel.setSavedDecisionPush(false)

        val state = viewModel.uiState.value
        assertEquals(DigestDay.THURSDAY, state.preferences?.digestDay)
        assertEquals(false, state.preferences?.emailDigestEnabled)
        assertEquals(false, state.preferences?.savedDecisionEmail)
    }

    @Test
    fun `a second change is not sent until the first save has answered`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        val first = CompletableDeferred<Unit>()
        repository.beforeUpdatePreferences = { first.await() }

        viewModel.setSavedDecisionPush(true)
        viewModel.setSavedDecisionEmail(true)
        assertEquals(1, repository.updatePreferencesCalls.size)
        repository.beforeUpdatePreferences = {}
        first.complete(Unit)

        val sent = repository.updatePreferencesCalls.map { it.savedDecisionPush to it.savedDecisionEmail }
        assertEquals(listOf(true to false, true to true), sent)
    }

    @Test
    fun `a late failure of an earlier save does not undo a later change`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        val first = CompletableDeferred<Unit>()
        val second = CompletableDeferred<Unit>()
        repository.beforeUpdatePreferences = {
            first.await()
            throw DomainError.NetworkUnavailable
        }
        viewModel.setSavedDecisionPush(true)
        viewModel.setSavedDecisionEmail(true)
        repository.beforeUpdatePreferences = { second.await() }

        first.complete(Unit)

        assertEquals(
            true,
            viewModel.uiState.value.preferences
                ?.savedDecisionPush,
        )
        assertEquals(
            true,
            viewModel.uiState.value.preferences
                ?.savedDecisionEmail,
        )
        assertNull(viewModel.uiState.value.saveError)
    }

    @Test
    fun `a failed last save goes back to what the server last accepted`() {
        val repository =
            FakeUserProfileRepository(
                fetchProfileResult = Result.success(saved),
                updatePreferencesResult =
                    Result.success(
                        aProfile(savedDecisionPush = true, savedDecisionEmail = false),
                    ),
            )
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        viewModel.setSavedDecisionPush(true)
        repository.updatePreferencesResult = Result.failure(DomainError.NetworkUnavailable)

        viewModel.setSavedDecisionEmail(true)

        assertEquals(
            true,
            viewModel.uiState.value.preferences
                ?.savedDecisionPush,
        )
        assertEquals(
            false,
            viewModel.uiState.value.preferences
                ?.savedDecisionEmail,
        )
        assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.saveError)
    }

    // Dispatched rather than unconfined, so that a cancellation reaches the queued save before it can resume.
    private fun TestScope.queueTwoSaves(
        repository: FakeUserProfileRepository,
        isAccountActive: () -> Boolean,
    ): Pair<ViewModelStore, CompletableDeferred<Unit>> {
        Dispatchers.setMain(StandardTestDispatcher(testScheduler))
        val viewModel = NotificationPreferencesViewModel(repository, isAccountActive)
        val store = ViewModelStore()
        ViewModelProvider.create(store, viewModelFactory { initializer { viewModel } })[
            NotificationPreferencesViewModel::class,
        ]
        viewModel.load()
        runCurrent()
        val first = CompletableDeferred<Unit>()
        repository.beforeUpdatePreferences = { first.await() }
        viewModel.setSavedDecisionPush(true)
        viewModel.setSavedDecisionEmail(true)
        runCurrent()
        repository.beforeUpdatePreferences = {}
        return store to first
    }

    @Test
    fun `a queued save is still sent after the screen is left`() =
        runTest {
            val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
            val (store, first) = queueTwoSaves(repository) { true }

            store.clear()
            first.complete(Unit)
            runCurrent()

            val sent = repository.updatePreferencesCalls.map { it.savedDecisionPush to it.savedDecisionEmail }
            assertEquals(listOf(true to false, true to true), sent)
        }

    @Test
    fun `a queued save is dropped once its account has gone`() =
        runTest {
            val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
            var isActive = true
            val (store, first) = queueTwoSaves(repository) { isActive }

            isActive = false
            store.clear()
            first.complete(Unit)
            runCurrent()

            assertEquals(1, repository.updatePreferencesCalls.size)
        }

    @Test
    fun `a second save that fails the same way counts as a new failure`() {
        val repository = FakeUserProfileRepository(fetchProfileResult = Result.success(saved))
        repository.updatePreferencesResult = Result.failure(DomainError.NetworkUnavailable)
        val viewModel = NotificationPreferencesViewModel(repository) { true }
        viewModel.load()
        viewModel.setSavedDecisionPush(true)
        val first = viewModel.uiState.value.failureCount

        viewModel.setSavedDecisionPush(true)

        assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.saveError)
        assertEquals(first + 1, viewModel.uiState.value.failureCount)
    }
}
