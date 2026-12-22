package uk.towncrierapp.data.api

import kotlinx.serialization.Serializable

// Shared because top-level `private` classes in one package still collide by name.
@Serializable
internal data class TestResponse(
    val id: String,
    val name: String,
)

@Serializable
internal data class TestBody(
    val title: String,
)
