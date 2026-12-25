package uk.towncrierapp.data.anonymous

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode

private val AREA_KEY = stringPreferencesKey("anonymousArea")

public class DataStoreAnonymousAreaRepository(
    private val dataStore: DataStore<Preferences>,
) : AnonymousAreaRepository {
    override val area: Flow<AnonymousArea?> =
        dataStore.data.map { it[AREA_KEY]?.let(::decode) }.distinctUntilChanged()

    override suspend fun save(area: AnonymousArea) {
        val dto =
            AnonymousAreaDto(
                id = area.id,
                name = area.name,
                postcode = area.postcode.value,
                latitude = area.centre.latitude,
                longitude = area.centre.longitude,
                radiusMetres = area.radiusMetres,
            )
        dataStore.edit { it[AREA_KEY] = Json.encodeToString(AnonymousAreaDto.serializer(), dto) }
    }

    override suspend fun clear() {
        dataStore.edit { it.remove(AREA_KEY) }
    }
}

@Serializable
private data class AnonymousAreaDto(
    val id: String,
    val name: String,
    val postcode: String,
    val latitude: Double,
    val longitude: Double,
    val radiusMetres: Double,
)

// An unreadable record reads as none, which sends the user back to the welcome screen rather than crashing.
@Suppress("SwallowedException")
private fun decode(json: String): AnonymousArea? =
    try {
        val dto = Json.decodeFromString(AnonymousAreaDto.serializer(), json)
        Postcode.parse(dto.postcode)?.let { postcode ->
            AnonymousArea(
                id = dto.id,
                name = dto.name,
                postcode = postcode,
                centre = Coordinate(dto.latitude, dto.longitude),
                radiusMetres =
                    dto.radiusMetres.coerceIn(AnonymousArea.MIN_RADIUS_METRES, AnonymousArea.MAX_RADIUS_METRES),
            )
        }
    } catch (e: IllegalArgumentException) {
        null
    }
