package uk.towncrierapp.presentation.errors

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import kotlin.test.assertEquals

class ErrorCopyTest {
    private val strings = StringResources()

    private fun copyFor(error: DomainError): Pair<String, String> {
        val copy = error.userCopy()
        return strings.text(copy.titleRes) to strings.text(copy.messageRes).format(copy.messageArg)
    }

    private val expected: List<Pair<DomainError, Pair<String, String>>> =
        listOf(
            DomainError.NetworkUnavailable to
                ("No Connection" to "Check your internet connection and try again."),
            DomainError.ServerError(500, "secret server words") to
                ("Server Error" to "The server encountered an error. Please try again later."),
            DomainError.SessionExpired to
                ("Session Expired" to "Your session has expired. Please sign in again."),
            DomainError.AuthenticationFailed("secret") to ("Sign In Failed" to "Unable to sign in. Please try again."),
            DomainError.AuthenticationCancelled to ("Sign In Failed" to "Unable to sign in. Please try again."),
            DomainError.LogoutFailed("secret") to ("Sign Out Failed" to "Unable to sign out. Please try again."),
            DomainError.NotFound to ("Not Found" to "The planning application could not be found."),
            DomainError.NotificationPermissionDenied to
                ("Something Went Wrong" to "Notification permission is required. Enable it in Settings."),
            DomainError.PurchasePending to
                ("Purchase Pending" to "Your purchase is waiting for approval. We'll unlock it once it's approved."),
            DomainError.PurchaseFailed to
                ("Purchase Error" to "There was a problem with your purchase. Please try again."),
            DomainError.PurchaseCancelled to
                ("Purchase Error" to "There was a problem with your purchase. Please try again."),
            DomainError.RestoreFailed to
                ("Purchase Error" to "There was a problem with your purchase. Please try again."),
            DomainError.ProductNotFound to
                ("Purchase Error" to "There was a problem with your purchase. Please try again."),
            DomainError.BillingUnavailable to
                ("Purchase Error" to "You can't buy a plan in the app just now. Please try again later."),
            DomainError.InsufficientEntitlement("pro") to
                ("Upgrade Required" to "This feature is on a higher plan. Upgrade to use it."),
            DomainError.CustomShapeRequiresPaidPlan to
                ("Upgrade Required" to "Draw a custom shape on Personal or Pro, instead of just a circle."),
            DomainError.DeviceLocalZoneLimitReached to
                ("Area Limit Reached" to "You can save one area on this device. Create a free account to add more."),
            DomainError.InvalidPostcode("ZZ1") to
                ("Invalid Postcode" to "The postcode 'ZZ1' doesn't look right. Please enter a valid UK postcode."),
            DomainError.GeocodingFailed("ZZ99 9ZZ") to
                (
                    "Postcode Not Found" to
                        "We couldn't find the location for that postcode. Please check and try again."
                ),
            DomainError.BoundaryVertexCount to ("Invalid Area" to "A custom area needs between 3 and 50 points."),
            DomainError.BoundaryDuplicatePoint to
                ("Invalid Area" to "A custom area can't have two points in the same place."),
            DomainError.BoundarySelfIntersecting to
                ("Invalid Area" to "This shape crosses itself. Try drawing it again without crossing lines."),
            DomainError.BoundaryOutOfBounds to ("Invalid Area" to "A custom area must be drawn within the UK."),
            DomainError.BoundaryTooLarge to
                ("Invalid Area" to "This area is too large. Try drawing a smaller shape."),
            DomainError.WatchZoneNameTaken to
                (
                    "Name Already Used" to
                        "You already have a watch zone with this name. Choose a different name."
                ),
            DomainError.TransactionAlreadyClaimed to
                (
                    "Subscription Already Claimed" to
                        "The subscription on this Google account is already linked to a different Town Crier " +
                        "account. Sign in with that account to use it, or get in touch and we'll sort it out."
                ),
            DomainError.WebhookUrlInvalid to
                ("Webhook Problem" to "Enter a public https address. Only port 443 works."),
            DomainError.WebhookFormatInvalid to ("Webhook Problem" to "Choose JSON, Slack or Discord."),
            DomainError.WebhookRequiresPro to ("Webhook Problem" to "Webhooks need a Pro subscription."),
            DomainError.WebhookTestCooldown to
                ("Webhook Problem" to "Wait 10 seconds before you send another test."),
            DomainError.WebhookNotFound to ("Webhook Problem" to "That webhook no longer exists."),
            DomainError.WorkTagsOutOfDate to
                (
                    "Something Went Wrong" to
                        "Those trade filters are out of date. Open Trade filters and pick again."
                ),
            DomainError.Unexpected("secret") to
                ("Something Went Wrong" to "An unexpected error occurred. Please try again."),
        )

    @Test
    fun `every error reads as it does on iOS, and never as the server or the exception worded it`() {
        expected.forEach { (error, copy) -> assertEquals(copy, copyFor(error), error::class.simpleName) }
    }

    @Test
    fun `the table covers every error`() {
        val cases = DomainError::class.java.declaredClasses.filter { DomainError::class.java.isAssignableFrom(it) }

        assertEquals(cases.toSet(), expected.map { it.first.javaClass }.toSet())
    }
}
