package uk.towncrierapp.domain.auth

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class DomainErrorTest {
    @Test
    fun `transient failures are retryable`() {
        assertTrue(DomainError.NetworkUnavailable.isRetryable)
        assertTrue(DomainError.ServerError(500, null).isRetryable)
        assertTrue(DomainError.Unexpected("boom").isRetryable)
        assertTrue(DomainError.SessionExpired.isRetryable)
        assertTrue(DomainError.PurchaseFailed.isRetryable)
        assertTrue(DomainError.RestoreFailed.isRetryable)
        assertTrue(DomainError.WebhookTestCooldown.isRetryable)
    }

    @Test
    fun `permanent or user-input failures are not retryable`() {
        assertFalse(DomainError.NotFound.isRetryable)
        assertFalse(DomainError.GeocodingFailed("CB1 2AD").isRetryable)
        assertFalse(DomainError.InsufficientEntitlement("personal").isRetryable)
        assertFalse(DomainError.AuthenticationFailed("cancelled").isRetryable)
        assertFalse(DomainError.InvalidPostcode("NOTAPOSTCODE").isRetryable)
        assertFalse(DomainError.WatchZoneNameTaken.isRetryable)
        assertFalse(DomainError.TransactionAlreadyClaimed.isRetryable)
        assertFalse(DomainError.WorkTagsOutOfDate.isRetryable)
        assertFalse(DomainError.PurchasePending.isRetryable)
    }

    @Test
    fun `GeocodingFailed carries the postcode that failed`() {
        val error = DomainError.GeocodingFailed("NOTAPOSTCODE")

        assertEquals("NOTAPOSTCODE", error.postcode)
        assertEquals(DomainError.GeocodingFailed("NOTAPOSTCODE"), error)
    }

    @Test
    fun `InsufficientEntitlement carries the required tier string`() {
        val error = DomainError.InsufficientEntitlement("personal")

        assertEquals("personal", error.required)
    }

    @Test
    fun `ServerError carries the status and body`() {
        val error = DomainError.ServerError(status = 503, body = "maintenance")

        assertEquals(503, error.status)
        assertEquals("maintenance", error.body)
    }

    @Test
    fun `same-case DomainError instances are equal`() {
        assertEquals(DomainError.InsufficientEntitlement("personal"), DomainError.InsufficientEntitlement("personal"))
        assertEquals(DomainError.ServerError(404, "x"), DomainError.ServerError(404, "x"))
        assertEquals(DomainError.SessionExpired, DomainError.SessionExpired)
    }

    @Test
    fun `Unexpected preserves the original throwable as its cause without affecting equality`() {
        val original = IllegalStateException("boom")

        val error = DomainError.Unexpected("wrapped", cause = original)

        assertEquals(original, error.cause)
        assertEquals(DomainError.Unexpected("wrapped"), error)
    }
}
