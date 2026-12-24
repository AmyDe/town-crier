package uk.towncrierapp.presentation.designsystem.components

import uk.towncrierapp.domain.auth.DomainError

/** Which picture stands for an error, so that the kind of failure is seen before it is read. */
internal enum class ErrorGlyph {
    NO_CONNECTION,
    SESSION_EXPIRED,
    SIGN_IN_FAILED,
    WARNING,
}

internal fun errorGlyph(error: DomainError): ErrorGlyph =
    when (error) {
        DomainError.NetworkUnavailable -> ErrorGlyph.NO_CONNECTION
        DomainError.SessionExpired -> ErrorGlyph.SESSION_EXPIRED
        is DomainError.AuthenticationFailed -> ErrorGlyph.SIGN_IN_FAILED
        else -> ErrorGlyph.WARNING
    }
