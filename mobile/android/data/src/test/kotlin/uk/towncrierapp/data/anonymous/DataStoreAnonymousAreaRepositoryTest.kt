package uk.towncrierapp.data.anonymous

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertNull

class DataStoreAnonymousAreaRepositoryTest {
    @TempDir
    lateinit var directory: File

    private val dataStore by lazy { PreferenceDataStoreFactory.create { File(directory, "test.preferences_pb") } }
    private val sut by lazy { DataStoreAnonymousAreaRepository(dataStore) }

    private suspend fun storeRaw(json: String) {
        dataStore.edit { it[stringPreferencesKey("anonymousArea")] = json }
    }

    @Test
    fun `there is no area until one is saved`() =
        runTest {
            assertNull(sut.area.first())
        }

    @Test
    fun `a saved area is read back and replaces the one before`() =
        runTest {
            sut.save(anAnonymousArea(id = "first"))
            val second = anAnonymousArea(id = "second", name = "Allotment", postcode = "SW1A 1AA", radiusMetres = 300.0)

            sut.save(second)

            assertEquals(second, sut.area.first())
        }

    @Test
    fun `clearing removes the area`() =
        runTest {
            sut.save(anAnonymousArea())

            sut.clear()

            assertNull(sut.area.first())
        }

    @Test
    fun `an unreadable record counts as no area`() =
        runTest {
            storeRaw("not json")

            assertNull(sut.area.first())
        }

    @Test
    fun `a stored radius outside the limits is brought inside them`() =
        runTest {
            storeRaw(
                """{"id":"a","name":"Home","postcode":"CB1 2AD","latitude":52.2,"longitude":0.12,"radiusMetres":9000}""",
            )

            assertEquals(5_000.0, sut.area.first()?.radiusMetres)
        }
}
