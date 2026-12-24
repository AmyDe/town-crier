import Foundation
import TownCrierDomain

final class SpyUserProfileRepository: UserProfileRepository, @unchecked Sendable {
  private(set) var createCallCount = 0
  var createResult: Result<ServerProfile, Error> = .success(
    ServerProfile(
      userId: "spy-user",
      tier: .free,
      pushEnabled: true,
      digestDay: .monday,
      emailDigestEnabled: true
    )
  )

  func create() async throws -> ServerProfile {
    createCallCount += 1
    return try createResult.get()
  }

  private(set) var fetchCallCount = 0
  var fetchResult: Result<ServerProfile?, Error> = .success(nil)

  var fetchDelay: Duration?

  var onFetch: (@MainActor () async -> Void)?

  func fetch() async throws -> ServerProfile? {
    fetchCallCount += 1
    if let fetchDelay {
      try await Task.sleep(for: fetchDelay)
    }
    let result = fetchResult
    await onFetch?()
    return try result.get()
  }

  struct UpdateCall: Equatable {
    let pushEnabled: Bool
    let digestDay: DayOfWeek
    let emailDigestEnabled: Bool
    let savedDecisionPush: Bool
    let savedDecisionEmail: Bool
  }

  private(set) var updateCalls: [UpdateCall] = []
  var updateResult: Result<ServerProfile, Error> = .success(
    ServerProfile(
      userId: "spy-user",
      tier: .free,
      pushEnabled: true,
      digestDay: .monday,
      emailDigestEnabled: true
    )
  )

  var onUpdate: (@MainActor () async -> Void)?

  func update(
    pushEnabled: Bool,
    digestDay: DayOfWeek,
    emailDigestEnabled: Bool,
    savedDecisionPush: Bool,
    savedDecisionEmail: Bool
  ) async throws -> ServerProfile {
    updateCalls.append(
      UpdateCall(
        pushEnabled: pushEnabled,
        digestDay: digestDay,
        emailDigestEnabled: emailDigestEnabled,
        savedDecisionPush: savedDecisionPush,
        savedDecisionEmail: savedDecisionEmail
      ))
    let result = updateResult
    await onUpdate?()
    return try result.get()
  }

  private(set) var deleteCallCount = 0
  var deleteResult: Result<Void, Error> = .success(())
  var onDelete: (() -> Void)?

  func delete() async throws {
    deleteCallCount += 1
    onDelete?()
    try deleteResult.get()
  }

  private(set) var exportDataCallCount = 0
  var exportDataResult: Result<Data, Error> = .success(Data("{}".utf8))

  func exportData() async throws -> Data {
    exportDataCallCount += 1
    return try exportDataResult.get()
  }
}
