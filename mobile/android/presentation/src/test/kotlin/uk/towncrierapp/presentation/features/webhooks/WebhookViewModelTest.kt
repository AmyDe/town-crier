package uk.towncrierapp.presentation.features.webhooks

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class WebhookViewModelTest {
    @Test
    fun `starts in the loading state`() {
        assertEquals(WebhookContent.Loading, WebhookHarness().state.content)
    }

    @Test
    fun `a non-Pro account with no webhook gets the upsell`() {
        listOf(SubscriptionTier.FREE, SubscriptionTier.PERSONAL).forEach { tier ->
            assertEquals(WebhookContent.Upsell, WebhookHarness(tier).loaded().state.content)
        }
    }

    @Test
    fun `a Pro account with no webhook gets the empty form`() {
        assertEquals(WebhookContent.Empty, WebhookHarness().loaded().state.content)
    }

    @Test
    fun `loading a webhook fills the form`() {
        val webhook = aWebhook(format = WebhookFormat.SLACK)

        val state = WebhookHarness(stored = webhook).loaded().state

        assertEquals(WebhookContent.Configured(webhook), state.content)
        assertEquals(webhook.url, state.url)
        assertEquals(WebhookFormat.SLACK, state.format)
    }

    @Test
    fun `an unknown format cannot be saved until one is picked`() {
        val harness = WebhookHarness(stored = aWebhook(format = null)).loaded()

        assertNull(harness.state.format)
        assertFalse(harness.state.canSave)

        harness.viewModel.setFormat(WebhookFormat.DISCORD)
        harness.viewModel.save()

        assertEquals(listOf("https://example.org/hook" to WebhookFormat.DISCORD), harness.repository.saveCalls)
    }

    @Test
    fun `a failed load can be retried`() {
        val harness = WebhookHarness()
        harness.repository.fetchFailure = DomainError.ServerError(500, null)
        harness.viewModel.load()

        assertEquals(WebhookContent.LoadFailed, harness.state.content)
        assertNull(harness.state.problem)

        harness.repository.fetchFailure = null
        harness.viewModel.load()

        assertEquals(WebhookContent.Empty, harness.state.content)
    }

    @Test
    fun `a load that failed for the session or the network also shows why`() {
        listOf(DomainError.SessionExpired, DomainError.NetworkUnavailable).forEach { error ->
            val harness = WebhookHarness()
            harness.repository.fetchFailure = error
            harness.viewModel.load()

            assertEquals(WebhookContent.LoadFailed, harness.state.content)
            assertEquals(WebhookProblem(error, WebhookOperation.LOAD), harness.state.problem)
        }
    }

    @Test
    fun `saving is off while the trimmed URL is empty`() {
        val harness = WebhookHarness().loaded()

        listOf("", "   ", "\n ").forEach { text ->
            harness.viewModel.setUrl(text)
            harness.viewModel.save()
            assertFalse(harness.state.canSave)
        }

        assertEquals(emptyList(), harness.repository.saveCalls)
    }

    @Test
    fun `saving sends the trimmed URL and the chosen format`() {
        val harness = WebhookHarness().loaded()
        harness.viewModel.setUrl("  https://example.org/hook \n")
        harness.viewModel.setFormat(WebhookFormat.DISCORD)

        harness.viewModel.save()

        assertEquals(listOf("https://example.org/hook" to WebhookFormat.DISCORD), harness.repository.saveCalls)
        assertEquals("https://example.org/hook", harness.state.url)
    }

    @Test
    fun `creating a webhook reveals its secret`() {
        val state = WebhookHarness().created().state

        assertEquals(aSecret, state.secret)
        assertTrue(state.showsSecret)
        assertTrue(state.content is WebhookContent.Configured)
    }

    @Test
    fun `replacing a webhook clears the revealed secret`() {
        val harness = WebhookHarness().created()

        harness.viewModel.save()

        assertNull(harness.state.secret)
    }

    @Test
    fun `only one operation runs at a time`() {
        val harness = WebhookHarness(stored = aWebhook()).loaded()
        harness.repository.gate = CompletableDeferred()

        harness.viewModel.save()
        assertTrue(harness.state.isBusy)
        harness.viewModel.save()
        harness.viewModel.sendTest()
        harness.viewModel.rotateSecret()
        harness.viewModel.confirmRemove()
        harness.repository.gate?.complete(Unit)

        assertEquals(1, harness.repository.saveCalls.size)
        assertEquals(0, harness.repository.testCalls)
        assertEquals(0, harness.repository.rotateCalls)
        assertEquals(0, harness.repository.removeCalls)
        assertFalse(harness.state.isBusy)
    }

    @Test
    fun `rotating reveals the new secret`() {
        val harness = WebhookHarness(stored = aWebhook()).loaded()

        harness.viewModel.rotateSecret()

        assertEquals(harness.repository.rotatedSecret, harness.state.secret)
    }

    @Test
    fun `asking to remove removes nothing until confirmed`() {
        val harness = WebhookHarness(stored = aWebhook()).loaded()

        harness.viewModel.askToRemove(true)
        assertTrue(harness.state.isConfirmingRemove)
        harness.viewModel.askToRemove(false)

        assertFalse(harness.state.isConfirmingRemove)
        assertEquals(0, harness.repository.removeCalls)
    }

    @Test
    fun `removing returns to the empty form or the upsell by tier`() {
        mapOf(
            SubscriptionTier.PRO to WebhookContent.Empty,
            SubscriptionTier.FREE to WebhookContent.Upsell,
        ).forEach { (tier, expected) ->
            val harness = WebhookHarness(tier, stored = aWebhook(format = null)).loaded()
            harness.viewModel.askToRemove(true)

            harness.viewModel.confirmRemove()

            assertEquals(expected, harness.state.content)
            assertEquals("", harness.state.url)
            assertEquals(WebhookFormat.JSON, harness.state.format)
            assertFalse(harness.state.isConfirmingRemove)
        }
    }

    @Test
    fun `removing forgets the secret`() {
        val harness = WebhookHarness().created()

        harness.viewModel.confirmRemove()

        assertNull(harness.state.secret)
    }

    @Test
    fun `copying puts the secret on the sensitive clipboard`() {
        val harness = WebhookHarness().created()

        harness.viewModel.secretControls.copy()

        assertEquals(listOf(aSecret), harness.clipboard.copied)
    }

    @Test
    fun `copying without a secret does nothing`() {
        val harness = WebhookHarness().loaded()

        harness.viewModel.secretControls.copy()

        assertEquals(emptyList(), harness.clipboard.copied)
    }

    @Test
    fun `leaving the screen forgets the secret and the test result`() {
        val harness = WebhookHarness().created()
        harness.viewModel.sendTest()

        harness.viewModel.reset()

        assertNull(harness.state.secret)
        assertNull(harness.state.testResult)
    }

    @Test
    fun `the secret is not in any printed form of the screen state`() {
        val state = WebhookHarness().created().state

        assertFalse(aSecret.value in state.toString())
    }

    @Test
    fun `a tier change rebuilds the upsell as the empty form and back`() {
        val harness = WebhookHarness(SubscriptionTier.FREE).loaded()

        harness.tier.value = SubscriptionTier.PRO
        assertEquals(WebhookContent.Empty, harness.state.content)

        harness.tier.value = SubscriptionTier.PERSONAL
        assertEquals(WebhookContent.Upsell, harness.state.content)
    }

    @Test
    fun `a tier change reads the webhook again and drops the secret`() {
        val harness = WebhookHarness().created()
        harness.repository.stored = aWebhook(isPaused = true)

        harness.tier.value = SubscriptionTier.FREE

        assertEquals(WebhookContent.Configured(aWebhook(isPaused = true)), harness.state.content)
        assertNull(harness.state.secret)
    }
}
