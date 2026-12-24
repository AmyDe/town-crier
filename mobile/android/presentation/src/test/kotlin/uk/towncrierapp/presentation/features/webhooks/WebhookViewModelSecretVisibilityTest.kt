package uk.towncrierapp.presentation.features.webhooks

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class WebhookViewModelSecretVisibilityTest {
    @Test
    fun `a Slack or Discord secret starts collapsed`() {
        listOf(WebhookFormat.SLACK, WebhookFormat.DISCORD).forEach { format ->
            assertFalse(WebhookHarness().created(format).state.showsSecret)
        }
    }

    @Test
    fun `a JSON or unknown format secret shows at once`() {
        assertTrue(WebhookHarness().created(WebhookFormat.JSON).state.showsSecret)

        val unknown = WebhookHarness(stored = aWebhook(format = null)).loaded()
        unknown.viewModel.rotateSecret()

        assertTrue(unknown.state.showsSecret)
    }

    @Test
    fun `revealing expands a collapsed secret`() {
        val harness = WebhookHarness().created(WebhookFormat.SLACK)

        harness.viewModel.secretControls.reveal()

        assertTrue(harness.state.showsSecret)
    }

    @Test
    fun `an unrevealed secret follows the selected format`() {
        val harness = WebhookHarness().created(WebhookFormat.JSON)

        harness.viewModel.setFormat(WebhookFormat.SLACK)
        assertFalse(harness.state.showsSecret)

        harness.viewModel.setFormat(WebhookFormat.JSON)
        assertTrue(harness.state.showsSecret)
    }

    @Test
    fun `an expanded secret stays expanded when the format changes`() {
        val harness = WebhookHarness().created(WebhookFormat.SLACK)
        harness.viewModel.secretControls.reveal()

        harness.viewModel.setFormat(WebhookFormat.DISCORD)

        assertTrue(harness.state.showsSecret)
    }

    @Test
    fun `each new secret starts collapsed again`() {
        val harness = WebhookHarness().created(WebhookFormat.SLACK)
        harness.viewModel.secretControls.reveal()

        harness.viewModel.rotateSecret()

        assertFalse(harness.state.showsSecret)
    }

    @Test
    fun `revealing without a secret does nothing`() {
        val harness = WebhookHarness().loaded()

        harness.viewModel.secretControls.reveal()

        assertFalse(harness.state.isSecretExpanded)
    }
}
