package uk.towncrierapp.buildlogic

const val PLACEHOLDER_MAPS_API_KEY = "PLACEHOLDER_MAPS_API_KEY_NOT_FOR_PLAY"

sealed interface ReleaseSigning {
    data object Unsigned : ReleaseSigning

    class Signed(
        val storeFile: String,
        val storePassword: String,
        val keyAlias: String,
        val keyPassword: String,
    ) : ReleaseSigning

    data class Incomplete(
        val missing: List<String>,
    ) : ReleaseSigning
}

fun releaseSigning(input: (String) -> String?): ReleaseSigning = ReleaseSigning.Unsigned

fun versionCodeFrom(value: String?): Int = 1

fun releaseProblems(
    signing: ReleaseSigning,
    mapsApiKey: String,
): List<String> = emptyList()
