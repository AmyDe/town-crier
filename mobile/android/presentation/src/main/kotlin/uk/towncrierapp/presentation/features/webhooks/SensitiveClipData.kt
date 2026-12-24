package uk.towncrierapp.presentation.features.webhooks

import android.content.ClipData
import android.content.ClipDescription
import android.os.PersistableBundle

/** Stops the system from showing the clip's text in its clipboard preview. */
public fun ClipData.markSensitive() {
    description.extras = PersistableBundle().apply { putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true) }
}
