package uk.towncrierapp.presentation.features.webhooks

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class WebhookViewModelFeedbackTest {
    private val actions: Map<WebhookOperation, WebhookViewModel.() -> Unit> =
        mapOf(
            WebhookOperation.SAVE to { save() },
            WebhookOperation.TEST to { sendTest() },
            WebhookOperation.ROTATE to { rotateSecret() },
            WebhookOperation.REMOVE to { confirmRemove() },
        )

    @Test
    fun `a failure names the action that failed`() {
        actions.forEach { (operation, act) ->
            val harness = WebhookHarness(stored = aWebhook()).loaded()
            val error = DomainError.ServerError(500, null)
            harness.repository.operationFailure = error

            harness.viewModel.act()

            assertEquals(WebhookProblem(error, operation), harness.state.problem)
            assertEquals(WebhookContent.Configured(aWebhook()), harness.state.content)
        }
    }

    @Test
    fun `a webhook that has gone returns to the form for the tier and says so`() {
        mapOf(
            SubscriptionTier.PRO to WebhookContent.Empty,
            SubscriptionTier.FREE to WebhookContent.Upsell,
        ).forEach { (tier, expected) ->
            val harness = WebhookHarness(tier, stored = aWebhook()).loaded()
            harness.viewModel.rotateSecret()
            harness.repository.operationFailure = DomainError.WebhookNotFound

            harness.viewModel.sendTest()

            assertEquals(expected, harness.state.content)
            assertNull(harness.state.secret)
            assertEquals("", harness.state.url)
            assertEquals(
                WebhookProblem(DomainError.WebhookNotFound, WebhookOperation.TEST),
                harness.state.problem,
            )
        }
    }

    @Test
    fun `a test event reports its result without reading the webhook again`() {
        val harness = WebhookHarness(stored = aWebhook()).loaded()

        harness.viewModel.sendTest()

        assertEquals(harness.repository.testResult, harness.state.testResult)
        assertEquals(1, harness.repository.fetchCalls)
    }

    @Test
    fun `the next action clears the previous error and test result`() {
        val harness = WebhookHarness(stored = aWebhook()).loaded()
        harness.viewModel.sendTest()
        harness.repository.operationFailure = DomainError.WebhookTestCooldown

        harness.viewModel.sendTest()
        assertNull(harness.state.testResult)

        harness.repository.operationFailure = null
        harness.viewModel.rotateSecret()

        assertNull(harness.state.problem)
    }

    @Test
    fun `a second action that fails the same way counts as a new failure`() {
        val harness = WebhookHarness(stored = aWebhook()).loaded()
        harness.repository.operationFailure = DomainError.NetworkUnavailable
        harness.viewModel.sendTest()
        val first = harness.state.failureCount

        harness.viewModel.sendTest()

        assertEquals(first + 1, harness.state.failureCount)
    }

    @Test
    fun `a second load that fails counts as a new failure`() {
        val harness = WebhookHarness(stored = aWebhook())
        harness.repository.fetchFailure = DomainError.ServerError(500, null)
        harness.viewModel.load()
        val first = harness.state.failureCount

        harness.viewModel.load()

        assertEquals(WebhookContent.LoadFailed, harness.state.content)
        assertEquals(first + 1, harness.state.failureCount)
    }
}
