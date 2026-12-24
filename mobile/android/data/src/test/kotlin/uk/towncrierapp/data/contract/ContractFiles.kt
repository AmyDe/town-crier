package uk.towncrierapp.data.contract

import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json
import java.io.File

@Serializable
internal data class ContractRoute(
    val method: String,
    val path: String,
    val contracts: List<Contract> = emptyList(),
) {
    fun matches(encodedPath: String): Boolean {
        val pattern =
            path
                .split("/")
                .joinToString("/") { segment ->
                    when {
                        segment.endsWith("...}") -> ".+"
                        segment.startsWith("{") -> "[^/]+"
                        else -> Regex.escape(segment)
                    }
                }
        return Regex(pattern).matches(encodedPath)
    }
}

@Serializable
internal data class Contract(
    val name: String,
    val clients: List<String>,
)

internal object ContractFiles {
    private val directory: File =
        File(
            requireNotNull(System.getProperty("contract.dir")) {
                "contract.dir is not set: run the tests through Gradle"
            },
        )

    fun androidContracts(): Map<String, ContractRoute> =
        Json { ignoreUnknownKeys = true }
            .decodeFromString(ListSerializer(ContractRoute.serializer()), File(directory, "routes.json").readText())
            .flatMap { route ->
                route.contracts.filter { "android" in it.clients }.map { it.name to route }
            }.toMap()

    fun request(name: String): String? = read("$name.request.json")

    fun response(name: String): String? = read("$name.response.json")

    private fun read(fileName: String): String? = File(directory, fileName).takeIf { it.exists() }?.readText()
}
