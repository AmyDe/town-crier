package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File

private const val EXPORT_FILE_NAME = "towncrier-data-export.json"

/** Where a data export is written before it is shared. It holds account data. */
public fun exportDirectory(cacheDir: File): File = File(cacheDir, "exports")

/** Writes a data export, replacing any earlier one. Throws `IOException` if it cannot. */
public fun exportWriter(
    cacheDir: File,
    dispatcher: CoroutineDispatcher = Dispatchers.IO,
): suspend (ByteArray) -> File =
    { bytes ->
        withContext(dispatcher) {
            val directory = exportDirectory(cacheDir).apply { mkdirs() }
            File(directory, EXPORT_FILE_NAME).apply { writeBytes(bytes) }
        }
    }
