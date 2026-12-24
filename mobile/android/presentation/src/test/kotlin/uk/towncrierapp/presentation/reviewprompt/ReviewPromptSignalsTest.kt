package uk.towncrierapp.presentation.reviewprompt

import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.yield
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.reviewprompt.FakeReviewPromptStore
import uk.towncrierapp.domain.reviewprompt.FakeReviewRequester
import uk.towncrierapp.domain.reviewprompt.ReviewPromptState
import uk.towncrierapp.domain.reviewprompt.ReviewPromptStore
import uk.towncrierapp.domain.reviewprompt.ReviewSignal
import uk.towncrierapp.domain.reviewprompt.aReviewPromptState
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ReviewPromptSignalsTest {
    private val store = FakeReviewPromptStore(aReviewPromptState())
    private val tracker = ReviewPromptTracker(store, FakeReviewRequester())

    @Test
    fun `a paid tier records the upgrade`() =
        runTest {
            tracker.recordUpgrade(flowOf(SubscriptionTier.FREE, SubscriptionTier.PRO))

            assertTrue(store.state.hasRecordedUpgrade)
        }

    @Test
    fun `a free tier records no upgrade`() =
        runTest {
            tracker.recordUpgrade(flowOf(SubscriptionTier.FREE))

            assertEquals(false, store.state.hasRecordedUpgrade)
        }

    @Test
    fun `signals that arrive together are each counted`() =
        runTest {
            val slow = SlowStore()
            val sut = ReviewPromptTracker(slow, FakeReviewRequester())

            launch { sut.recordSignal(ReviewSignal.TappedPortal) }
            launch { sut.recordSignal(ReviewSignal.OpenedAlert) }
            testScheduler.advanceUntilIdle()

            assertEquals(5, slow.state.engagementScore)
        }

    @Test
    fun `the first appearance is not a reactivation`() {
        assertEquals(false, ForegroundState().resumed())
    }

    @Test
    fun `coming back from the background is a reactivation`() {
        val sut = ForegroundState()
        sut.resumed()
        sut.stopped(isChangingConfigurations = false)

        assertEquals(true, sut.resumed())
    }

    @Test
    fun `a rotation or a dialog is no new appearance`() {
        val sut = ForegroundState()
        sut.resumed()
        assertNull(sut.resumed())
        sut.stopped(isChangingConfigurations = true)

        assertNull(sut.resumed())
    }
}

private class SlowStore : ReviewPromptStore {
    var state = aReviewPromptState()

    override suspend fun load(): ReviewPromptState {
        val loaded = state
        yield()
        return loaded
    }

    override suspend fun save(state: ReviewPromptState) {
        yield()
        this.state = state
    }
}
