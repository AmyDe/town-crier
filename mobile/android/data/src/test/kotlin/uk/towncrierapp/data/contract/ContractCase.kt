package uk.towncrierapp.data.contract

import kotlinx.serialization.descriptors.SerialDescriptor
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiClient

/**
 * How Android meets one contract.
 *
 * @param path the encoded path [exercise] must request.
 * @param responseDescriptor what decodes the response golden, or `null` if the repository discards the body.
 * @param ignoredKeys exactly the response golden keys that Android does not read.
 * @param exercise calls the real repository and asserts every domain value it returns.
 * @param exerciseAnonymous takes the place of [exercise] for a route that needs no session.
 */
internal class ContractCase(
    val path: String,
    val responseDescriptor: SerialDescriptor? = null,
    val ignoredKeys: Set<String> = emptySet(),
    val exerciseAnonymous: (suspend (AnonymousApiClient) -> Unit)? = null,
    val exercise: suspend (ApiClient) -> Unit = {},
)

internal fun anonymousContractCase(
    path: String,
    responseDescriptor: SerialDescriptor,
    ignoredKeys: Set<String> = emptySet(),
    exercise: suspend (AnonymousApiClient) -> Unit,
): ContractCase = ContractCase(path, responseDescriptor, ignoredKeys, exerciseAnonymous = exercise)
