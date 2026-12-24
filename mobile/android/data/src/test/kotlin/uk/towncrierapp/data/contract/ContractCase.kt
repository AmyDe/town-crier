package uk.towncrierapp.data.contract

import kotlinx.serialization.descriptors.SerialDescriptor
import uk.towncrierapp.data.api.ApiClient

/**
 * How Android meets one contract.
 *
 * @param path the encoded path [exercise] must request.
 * @param responseDescriptor what decodes the response golden, or `null` if the repository discards the body.
 * @param ignoredKeys exactly the response golden keys that Android does not read.
 * @param exercise calls the real repository and asserts every domain value it returns.
 */
internal class ContractCase(
    val path: String,
    val responseDescriptor: SerialDescriptor? = null,
    val ignoredKeys: Set<String> = emptySet(),
    val exercise: suspend (ApiClient) -> Unit,
)
