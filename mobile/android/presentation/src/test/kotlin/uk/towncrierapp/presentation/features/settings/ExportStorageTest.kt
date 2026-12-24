package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import java.io.File
import kotlin.test.assertEquals

class ExportStorageTest {
    @TempDir
    lateinit var cacheDir: File

    @Test
    fun `each export replaces the last one inside the directory that sign-out deletes`() =
        runTest {
            val write = exportWriter(cacheDir, StandardTestDispatcher(testScheduler))

            write("first, and longer".toByteArray())
            val file = write("second".toByteArray())

            assertEquals("second", file.readText())
            assertEquals(listOf(file), exportDirectory(cacheDir).listFiles()?.toList())
        }
}
