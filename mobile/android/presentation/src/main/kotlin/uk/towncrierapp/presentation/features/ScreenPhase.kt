package uk.towncrierapp.presentation.features

import uk.towncrierapp.domain.auth.DomainError

/** What a loading screen shows: exactly one of these. */
public sealed interface ScreenPhase {
    public data object Loading : ScreenPhase

    public data object Content : ScreenPhase

    public data object Empty : ScreenPhase

    public data class Failed(
        public val error: DomainError,
    ) : ScreenPhase
}

// Content wins, so a reload or a failed reload never takes the screen away from what is already there.
internal fun screenPhase(
    hasContent: Boolean,
    isLoading: Boolean,
    error: DomainError?,
): ScreenPhase =
    when {
        hasContent -> ScreenPhase.Content
        isLoading -> ScreenPhase.Loading
        error != null -> ScreenPhase.Failed(error)
        else -> ScreenPhase.Empty
    }
