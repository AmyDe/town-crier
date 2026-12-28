import Foundation
import TownCrierDomain
import os

/// Ensures the user has a server-side profile (POST /v1/me) and returns its
/// subscription tier.
///
/// `POST /v1/me` is idempotent server-side: it returns the existing profile
/// when one is already present, and creates one otherwise.
public final class ServerTierResolver: Sendable {
  private static let logger = Logger(
    subsystem: "uk.towncrierapp",
    category: "ServerTierResolver"
  )

  private let userProfileRepository: UserProfileRepository

  public init(userProfileRepository: UserProfileRepository) {
    self.userProfileRepository = userProfileRepository
  }

  /// Ensures the server profile exists and returns its tier, or `nil` when the
  /// call fails, so callers can tell "ensure failed" from a genuine free tier.
  public func ensureServerProfileTier() async -> SubscriptionTier? {
    do {
      let profile = try await userProfileRepository.create()
      return profile.tier
    } catch {
      // `notice`, not `error`: `SubscriptionTierResolver` recovers from this failure.
      Self.logger.notice(
        """
        Failed to ensure server profile for subscription tier: \
        \(error.localizedDescription, privacy: .public)
        """
      )
      return nil
    }
  }
}
