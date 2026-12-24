package uk.towncrierapp.data.map

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.emptyPreferences
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.domain.watchzones.WatchZoneId
import java.io.File
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

/** The `lastSelectedZone.map` DataStore latch. */
class DataStoreMapPreferencesStoreTest {
    private fun aDataStore(directory: File) =
        PreferenceDataStoreFactory.create { File(directory, "test.preferences_pb") }

    @Test
    fun `clearing forgets the selected zone`(
        @TempDir directory: File,
    ) = runTest {
        val sut = DataStoreMapPreferencesStore(aDataStore(directory))
        sut.writeLastSelectedZoneId(WatchZoneId("wz-1"))

        sut.clearLastSelectedZoneId()

        assertNull(sut.readLastSelectedZoneId())
    }

    @Test
    fun `readLastSelectedZoneId returns null when nothing has been written yet`(
        @TempDir directory: File,
    ) = runTest {
        val sut = DataStoreMapPreferencesStore(aDataStore(directory))

        assertNull(sut.readLastSelectedZoneId())
    }

    @Test
    fun `writeLastSelectedZoneId then readLastSelectedZoneId round-trips the zone id`(
        @TempDir directory: File,
    ) = runTest {
        val sut = DataStoreMapPreferencesStore(aDataStore(directory))

        sut.writeLastSelectedZoneId(WatchZoneId("wz-9"))

        assertEquals(WatchZoneId("wz-9"), sut.readLastSelectedZoneId())
    }

    @Test
    fun `writeLastSelectedZoneId swallows an IOException from the underlying DataStore`() =
        runTest {
            val sut = DataStoreMapPreferencesStore(ThrowingDataStore(IOException("disk full")))

            sut.writeLastSelectedZoneId(WatchZoneId("wz-9"))
        }

    @Test
    fun `writeLastSelectedZoneId rethrows a CancellationException from the underlying DataStore`() =
        runTest {
            val sut = DataStoreMapPreferencesStore(ThrowingDataStore(CancellationException("cancelled")))

            assertFailsWith<CancellationException> { sut.writeLastSelectedZoneId(WatchZoneId("wz-9")) }
        }

    @Test
    fun `clearLastSelectedZoneId reports a failed write, so the caller knows the value is still there`() =
        runTest {
            val sut = DataStoreMapPreferencesStore(ThrowingDataStore(IOException("disk full")))

            assertFailsWith<IOException> { sut.clearLastSelectedZoneId() }
        }
}

/** A [DataStore] whose `updateData` (and so `edit { }`) always throws [exception]. */
private class ThrowingDataStore(
    private val exception: Throwable,
) : DataStore<Preferences> {
    override val data = flowOf(emptyPreferences())

    override suspend fun updateData(transform: suspend (t: Preferences) -> Preferences): Preferences = throw exception
}
