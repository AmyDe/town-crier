package uk.towncrierapp.data.subscriptions

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class DataStoreBoughtPlanStoreTest {
    @Test
    fun `the bought period is kept until cleared`(
        @TempDir directory: File,
    ) = runTest {
        val sut = DataStoreBoughtPlanStore(PreferenceDataStoreFactory.create { File(directory, "test.preferences_pb") })
        assertNull(sut.read())

        sut.write(SubscriptionPeriod.ANNUAL)
        assertEquals(SubscriptionPeriod.ANNUAL, sut.read())

        sut.clear()
        assertNull(sut.read())
    }
}
