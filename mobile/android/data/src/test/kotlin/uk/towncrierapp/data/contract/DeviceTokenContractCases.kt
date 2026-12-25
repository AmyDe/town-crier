package uk.towncrierapp.data.contract

import uk.towncrierapp.data.devicetoken.ApiDeviceTokenRepository

private const val DEVICE_TOKEN_PATH = "/v1/me/device-token"
private const val DEVICE_TOKEN = "not-a-real-device-token"

internal val deviceTokenContractCases: Map<String, ContractCase> =
    mapOf(
        "device-token-register-android" to
            ContractCase(path = DEVICE_TOKEN_PATH) { client ->
                ApiDeviceTokenRepository(client).register(DEVICE_TOKEN)
            },
        "device-token-remove" to
            ContractCase(path = DEVICE_TOKEN_PATH) { client ->
                ApiDeviceTokenRepository(client).remove(DEVICE_TOKEN)
            },
    )
