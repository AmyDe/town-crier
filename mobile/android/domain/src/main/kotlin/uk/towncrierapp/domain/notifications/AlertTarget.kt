package uk.towncrierapp.domain.notifications

import uk.towncrierapp.domain.applications.PlanningApplicationId

private const val MAX_REFERENCE_LENGTH = 200
private const val MAX_AUTHORITY_LENGTH = 9

/**
 * The application a push about one application names, or `null` for a push that only opens the app. [data] is
 * untrusted: the authority must be a positive number, and the reference must not be able to change a request path.
 */
public fun alertTarget(data: Map<String, String>): PlanningApplicationId? {
    val reference = data["applicationRef"]?.takeIf(::isSafeReference) ?: return null
    val authority = data["authorityId"]?.takeIf(::isAuthorityId) ?: return null
    return PlanningApplicationId(authority = authority, name = reference)
}

private fun isAuthorityId(value: String): Boolean =
    value.length <= MAX_AUTHORITY_LENGTH && value.all { it in '0'..'9' } && value.any { it != '0' }

private fun isSafeReference(value: String): Boolean =
    value.isNotBlank() &&
        value.length <= MAX_REFERENCE_LENGTH &&
        value.none { it.isISOControl() || it in "?#\\" } &&
        value.split('/').none { it == "." || it == ".." }
