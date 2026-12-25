import Foundation
import Testing

@testable import TownCrierData

extension IOSContract {
  func verifyDeviceToken(_ harness: ContractHarness) async throws {
    let token = "not-a-real-device-token"
    let service = APINotificationService(apiClient: harness.apiClient)

    if self == .deviceTokenRegister {
      try await service.registerDeviceToken(token)
      try harness.expectSent("PUT", "/v1/me/device-token")
    } else {
      // The service removes only a token that it registered itself.
      try harness.queueEmptyResponse()
      try await service.registerDeviceToken(token)
      try await service.removeDeviceToken()
      try harness.expectSent("DELETE", "/v1/me/device-token", preceding: 1)
    }

    try harness.expectBodyMatchesGolden()
  }
}
