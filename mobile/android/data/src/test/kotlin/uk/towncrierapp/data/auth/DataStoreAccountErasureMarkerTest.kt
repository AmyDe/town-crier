package uk.towncrierapp.data.auth

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import java.io.File
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class DataStoreAccountErasureMarkerTest {
    @Test
    fun `nothing is pending until it is set, and it round-trips`(
        @TempDir directory: File,
    ) = runTest {
        val sut =
            DataStoreAccountErasureMarker(
                PreferenceDataStoreFactory.create { File(directory, "test.preferences_pb") },
            )
        assertFalse(sut.isErasurePending())

        sut.setErasurePending(true)

        assertTrue(sut.isErasurePending())
    }
}
