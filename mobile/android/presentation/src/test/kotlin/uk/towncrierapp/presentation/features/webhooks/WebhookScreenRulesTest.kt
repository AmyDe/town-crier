package uk.towncrierapp.presentation.features.webhooks

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.webhooks.WebhookDelivery
import uk.towncrierapp.domain.webhooks.WebhookStatus
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class WebhookScreenRulesTest {
    private fun configured(
        isPaused: Boolean = false,
        status: WebhookStatus = WebhookStatus.ACTIVE,
    ) = WebhookUiState(content = WebhookContent.Configured(aWebhook(isPaused = isPaused, status = status)))

    @Test
    fun `a paused webhook offers only Remove and no form`() {
        val state = configured(isPaused = true)

        assertEquals(listOf(WebhookAction.REMOVE), state.actions)
        assertFalse(state.showsEditableForm)
    }

    @Test
    fun `a live webhook offers test, rotate and remove beside the form`() {
        val state = configured()

        assertEquals(listOf(WebhookAction.SEND_TEST, WebhookAction.ROTATE_SECRET, WebhookAction.REMOVE), state.actions)
        assertTrue(state.showsEditableForm)
    }

    @Test
    fun `only the empty form and a live webhook can be edited`() {
        assertTrue(WebhookUiState(content = WebhookContent.Empty).showsEditableForm)
        listOf(WebhookContent.Loading, WebhookContent.LoadFailed, WebhookContent.Upsell).forEach {
            val state = WebhookUiState(content = it)
            assertFalse(state.showsEditableForm)
            assertEquals(emptyList(), state.actions)
        }
    }

    @Test
    fun `a pause wins over a switch-off`() {
        assertEquals(WebhookDelivery.ACTIVE, aWebhook().delivery)
        assertEquals(WebhookDelivery.SWITCHED_OFF, aWebhook(status = WebhookStatus.DISABLED).delivery)
        assertEquals(WebhookDelivery.PAUSED, aWebhook(status = WebhookStatus.DISABLED, isPaused = true).delivery)
    }
}
