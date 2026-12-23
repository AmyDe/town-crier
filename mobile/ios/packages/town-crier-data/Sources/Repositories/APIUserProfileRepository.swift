import Foundation
import TownCrierDomain

/// Manages the user's server-side profile via the Town Crier API.
public final class APIUserProfileRepository: UserProfileRepository, Sendable {
  private let apiClient: URLSessionAPIClient

  public init(apiClient: URLSessionAPIClient) {
    self.apiClient = apiClient
  }

  public func create() async throws -> ServerProfile {
    do {
      let dto: ServerProfileDTO = try await apiClient.request(.post("/v1/me"))
      return dto.toDomain()
    } catch let domainError as DomainError {
      throw domainError
    } catch {
      throw error.toThrowableDomainError()
    }
  }

  public func fetch() async throws -> ServerProfile? {
    do {
      let dto: ServerProfileDTO = try await apiClient.request(.get("/v1/me"))
      return dto.toDomain()
    } catch APIError.notFound {
      return nil
    } catch let domainError as DomainError {
      throw domainError
    } catch {
      throw error.toThrowableDomainError()
    }
  }

  public func update(
    pushEnabled: Bool,
    digestDay: DayOfWeek,
    emailDigestEnabled: Bool,
    savedDecisionPush: Bool,
    savedDecisionEmail: Bool
  ) async throws -> ServerProfile {
    let body = UpdateProfileRequest(
      pushEnabled: pushEnabled,
      digestDay: digestDay,
      emailDigestEnabled: emailDigestEnabled,
      savedDecisionPush: savedDecisionPush,
      savedDecisionEmail: savedDecisionEmail
    )
    do {
      let dto: ServerProfileDTO = try await apiClient.request(
        .patch("/v1/me", body: body)
      )
      return dto.toDomain()
    } catch let domainError as DomainError {
      throw domainError
    } catch {
      throw error.toThrowableDomainError()
    }
  }

  public func delete() async throws {
    do {
      let _: EmptyResponse = try await apiClient.request(.delete("/v1/me"))
    } catch let domainError as DomainError {
      throw domainError
    } catch {
      throw error.toThrowableDomainError()
    }
  }

  public func exportData() async throws -> Data {
    do {
      // Raw bytes, no decode: the GDPR export is opaque to the client and must
      // stay byte-stable with what the server produced (GET /v1/me/data).
      return try await apiClient.requestData(.get("/v1/me/data"))
    } catch let domainError as DomainError {
      throw domainError
    } catch {
      throw error.toThrowableDomainError()
    }
  }
}

// MARK: - DTOs

struct ServerProfileDTO: Decodable, Sendable {
  let userId: String
  let tier: String
  let pushEnabled: Bool
  let digestDay: String
  let emailDigestEnabled: Bool
  let savedDecisionPush: Bool
  let savedDecisionEmail: Bool
  let subscriptionSource: String?
  let subscriptionAutoRenew: Bool
  let subscriptionPeriodEnd: String?
  let appAccountToken: String?

  enum CodingKeys: String, CodingKey {
    case userId
    case tier
    case subscriptionSource
    case subscriptionAutoRenew
    case subscriptionPeriodEnd
    case appAccountToken
    case pushEnabled
    case digestDay
    case emailDigestEnabled
    case savedDecisionPush
    case savedDecisionEmail
  }

  init(from decoder: any Decoder) throws {
    let container = try decoder.container(keyedBy: CodingKeys.self)
    userId = try container.decode(String.self, forKey: .userId)
    tier = try container.decode(String.self, forKey: .tier)
    pushEnabled = try container.decode(Bool.self, forKey: .pushEnabled)
    digestDay = try container.decodeIfPresent(String.self, forKey: .digestDay) ?? "Monday"
    emailDigestEnabled =
      try container.decodeIfPresent(Bool.self, forKey: .emailDigestEnabled)
      ?? true
    savedDecisionPush =
      try container.decodeIfPresent(Bool.self, forKey: .savedDecisionPush)
      ?? true
    savedDecisionEmail =
      try container.decodeIfPresent(Bool.self, forKey: .savedDecisionEmail)
      ?? true
    subscriptionSource = try container.decodeIfPresent(String.self, forKey: .subscriptionSource)
    subscriptionAutoRenew =
      try container.decodeIfPresent(Bool.self, forKey: .subscriptionAutoRenew)
      ?? false
    subscriptionPeriodEnd = try container.decodeIfPresent(
      String.self, forKey: .subscriptionPeriodEnd)
    appAccountToken = try container.decodeIfPresent(String.self, forKey: .appAccountToken)
  }

  func toDomain() -> ServerProfile {
    ServerProfile(
      userId: userId,
      tier: SubscriptionTier(rawValue: tier.lowercased()) ?? .free,
      pushEnabled: pushEnabled,
      digestDay: DayOfWeek(rawValue: digestDay) ?? .monday,
      emailDigestEnabled: emailDigestEnabled,
      savedDecisionPush: savedDecisionPush,
      savedDecisionEmail: savedDecisionEmail,
      subscriptionSource: subscriptionSource.flatMap(SubscriptionSource.init(rawValue:)),
      subscriptionAutoRenew: subscriptionAutoRenew,
      subscriptionPeriodEnd: subscriptionPeriodEnd.flatMap(DotNetTimeParser.date(from:)),
      appAccountToken: appAccountToken.flatMap(UUID.init(uuidString:))
    )
  }
}

struct UpdateProfileRequest: Encodable, Sendable {
  let pushEnabled: Bool
  let digestDay: DayOfWeek
  let emailDigestEnabled: Bool
  let savedDecisionPush: Bool
  let savedDecisionEmail: Bool

  enum CodingKeys: String, CodingKey {
    case pushEnabled
    case digestDay
    case emailDigestEnabled
    case savedDecisionPush
    case savedDecisionEmail
  }
}
