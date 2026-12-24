package uk.towncrierapp.buildlogic

/** Stands in for the Maps key where a release only has to compile. A signed release rejects it. */
const val PLACEHOLDER_MAPS_API_KEY = "PLACEHOLDER_MAPS_API_KEY_NOT_FOR_PLAY"

private const val KEYSTORE_PATH = "ANDROID_UPLOAD_KEYSTORE_PATH"
private const val KEYSTORE_PASSWORD = "ANDROID_KEYSTORE_PASSWORD"
private const val KEY_ALIAS = "ANDROID_KEY_ALIAS"
private const val KEY_PASSWORD = "ANDROID_KEY_PASSWORD"

/** How a release build is signed, given the four signing inputs. */
sealed interface ReleaseSigning {
    data object Unsigned : ReleaseSigning

    // Not a data class: a generated toString would print the passwords.
    class Signed(
        val storeFile: String,
        val storePassword: String,
        val keyAlias: String,
        val keyPassword: String,
    ) : ReleaseSigning

    /** Only some inputs are set. [missing] names the others. */
    data class Incomplete(
        val missing: List<String>,
    ) : ReleaseSigning
}

/** Reads the signing inputs by name through [input]. A blank value counts as unset. */
fun releaseSigning(input: (String) -> String?): ReleaseSigning {
    val names = listOf(KEYSTORE_PATH, KEYSTORE_PASSWORD, KEY_ALIAS, KEY_PASSWORD)
    val values = names.associateWith { name -> input(name).orEmpty() }
    val missing = names.filter { values.getValue(it).isBlank() }
    return when (missing.size) {
        names.size -> ReleaseSigning.Unsigned
        0 ->
            ReleaseSigning.Signed(
                storeFile = values.getValue(KEYSTORE_PATH),
                storePassword = values.getValue(KEYSTORE_PASSWORD),
                keyAlias = values.getValue(KEY_ALIAS),
                keyPassword = values.getValue(KEY_PASSWORD),
            )
        else -> ReleaseSigning.Incomplete(missing)
    }
}

/**
 * The version code for the passed [value], or 1 when none is passed.
 *
 * @throws IllegalArgumentException if [value] is not a positive integer.
 */
fun versionCodeFrom(value: String?): Int {
    if (value == null) return 1
    return requireNotNull(value.toIntOrNull()?.takeIf { it > 0 }) {
        "versionCode must be a positive integer, but was \"$value\"."
    }
}

/** Why a release artifact must not be packaged. Empty when it can be. No message holds an input value. */
fun releaseProblems(
    signing: ReleaseSigning,
    mapsApiKey: String,
): List<String> =
    buildList {
        if (signing is ReleaseSigning.Incomplete) {
            add(
                "Release signing is incomplete. Set ${signing.missing.joinToString()}, " +
                    "or set none of the signing inputs to build unsigned.",
            )
        }
        if (mapsApiKey.isBlank()) {
            add(
                "MAPS_API_KEY is blank, and a release without it has no map. " +
                    "Pass -PMAPS_API_KEY=<key> or set it in ~/.gradle/gradle.properties.",
            )
        }
        if (signing is ReleaseSigning.Signed && mapsApiKey == PLACEHOLDER_MAPS_API_KEY) {
            add("MAPS_API_KEY is $PLACEHOLDER_MAPS_API_KEY, which a signed release must not ship. Pass the real key.")
        }
    }
