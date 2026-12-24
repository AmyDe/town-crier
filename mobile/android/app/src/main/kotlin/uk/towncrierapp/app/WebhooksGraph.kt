package uk.towncrierapp.app

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import uk.towncrierapp.data.webhooks.ApiWebhookRepository
import uk.towncrierapp.domain.webhooks.WebhookRepository
import uk.towncrierapp.presentation.features.webhooks.SensitiveClipboard
import uk.towncrierapp.presentation.features.webhooks.markSensitive

internal class WebhooksGraph(
    core: AppCore,
) {
    val repository: WebhookRepository = ApiWebhookRepository(core.apiClient)

    val secretClipboard =
        SensitiveClipboard { secret ->
            val manager =
                core.platform.context.value
                    .getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
            manager.setPrimaryClip(ClipData.newPlainText(null, secret.value).apply { markSensitive() })
        }
}
