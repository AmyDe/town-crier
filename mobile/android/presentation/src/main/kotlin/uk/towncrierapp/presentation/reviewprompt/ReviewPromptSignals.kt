package uk.towncrierapp.presentation.reviewprompt

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.firstOrNull
import uk.towncrierapp.domain.reviewprompt.ReviewSignal
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/** Records [ReviewSignal.Upgraded] once [tier] is a paid one. The policy counts it once per device. */
public suspend fun ReviewPromptTracker.recordUpgrade(tier: Flow<SubscriptionTier>) {
    if (tier.firstOrNull { it != SubscriptionTier.FREE } != null) recordSignal(ReviewSignal.Upgraded)
}

/** Tells a return from the background apart from a first appearance and from a rotation. */
public class ForegroundState {
    private var hasAppeared = false
    private var isInBackground = false

    /** Returns `null` if the app was already in front, else whether it came back from the background. */
    public fun resumed(): Boolean? {
        val isReactivation = isInBackground
        isInBackground = false
        if (hasAppeared && !isReactivation) return null
        hasAppeared = true
        return isReactivation
    }

    public fun stopped(isChangingConfigurations: Boolean) {
        if (!isChangingConfigurations) isInBackground = true
    }
}
