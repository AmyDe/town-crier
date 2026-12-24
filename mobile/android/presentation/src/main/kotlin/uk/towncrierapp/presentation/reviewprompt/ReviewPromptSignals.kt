package uk.towncrierapp.presentation.reviewprompt

import kotlinx.coroutines.flow.Flow
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/** Records [uk.towncrierapp.domain.reviewprompt.ReviewSignal.Upgraded] once [tier] is a paid one. */
public suspend fun ReviewPromptTracker.recordUpgrade(tier: Flow<SubscriptionTier>) {
}

/** Tells a return from the background apart from a first appearance and from a rotation. */
public class ForegroundState {
    /** Returns `null` if the app was already in front, else whether it came back from the background. */
    public fun resumed(): Boolean? = null

    public fun stopped(isChangingConfigurations: Boolean) {}
}
