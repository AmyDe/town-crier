package uk.towncrierapp.presentation.session

public sealed interface SessionState {
    /** Stored credentials have not been checked yet, or an ended session's data is being erased. */
    public data object Restoring : SessionState

    public data object SignedOut : SessionState

    public class SignedIn(
        public val account: AccountScope,
    ) : SessionState

    /** Signed out because the session could no longer be used. */
    public data object Expired : SessionState
}
