package uk.towncrierapp.presentation.features.settings

import java.io.File

/** Where a data export is written before it is shared. It holds account data. */
public fun exportDirectory(cacheDir: File): File = File(cacheDir, "exports")
