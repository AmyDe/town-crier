import Foundation
import TownCrierDomain

/// ViewModel for the in-app notification preferences screen. Setters do nothing
/// unless the profile is loaded. Otherwise they update optimistically, PATCH the
/// full set of preferences and roll back on failure.
@MainActor
public final class NotificationPreferencesViewModel: ObservableObject, ErrorHandlingViewModel {
  /// The saved preferences as held by the server.
  public struct Preferences: Equatable, Sendable {
    /// Not user-facing, but every update must send it back.
    public let pushEnabled: Bool
    public var savedDecisionPush: Bool
    public var savedDecisionEmail: Bool
    public var emailDigestEnabled: Bool
    public var digestDay: DayOfWeek

    init(_ profile: ServerProfile) {
      pushEnabled = profile.pushEnabled
      savedDecisionPush = profile.savedDecisionPush
      savedDecisionEmail = profile.savedDecisionEmail
      emailDigestEnabled = profile.emailDigestEnabled
      digestDay = profile.digestDay
    }
  }

  public enum ProfileState: Equatable, Sendable {
    case loading
    case loaded(Preferences)
    case failed(DomainError)
  }

  @Published public private(set) var profileState: ProfileState = .loading
  @Published public private(set) var watchZoneCount: Int?
  /// Reflects the system notification permission. `nil` until the first
  /// `load()` completes — the view treats `nil` as "no section, no flash".
  @Published public private(set) var authorizationStatus: NotificationAuthorizationStatus?
  /// Save and permission failures. Load failures are in ``profileState``.
  @Published public internal(set) var error: DomainError?

  /// `nil` unless the profile is loaded.
  public var preferences: Preferences? {
    guard case .loaded(let preferences) = profileState else { return nil }
    return preferences
  }

  /// Changes on every `load()`, so work from an earlier load can be told apart.
  public private(set) var loadGeneration = 0

  private let userProfileRepository: UserProfileRepository
  private let watchZoneRepository: WatchZoneRepository
  private let notificationService: NotificationService

  public init(
    userProfileRepository: UserProfileRepository,
    watchZoneRepository: WatchZoneRepository,
    notificationService: NotificationService
  ) {
    self.userProfileRepository = userProfileRepository
    self.watchZoneRepository = watchZoneRepository
    self.notificationService = notificationService
  }

  /// Loads the server profile, watch-zone count and permission status. A
  /// cancelled load leaves ``profileState`` at `loading`. A watch-zone count
  /// failure leaves the count `nil`.
  public func load() async {
    error = nil
    loadGeneration += 1
    let generation = loadGeneration
    profileState = .loading

    async let profileResult = loadProfile()
    async let zoneCount = loadZoneCount()
    async let status = notificationService.authorizationStatus()

    let resolvedState = await profileResult
    let count = await zoneCount
    let resolvedStatus = await status

    guard generation == loadGeneration else { return }
    profileState = resolvedState
    watchZoneCount = count
    authorizationStatus = resolvedStatus
  }

  /// Asks the system for notification permission, then re-reads the status
  /// even if the request throws, so "Don't allow" still produces `.denied`.
  public func requestPermission() async {
    error = nil
    do {
      _ = try await notificationService.requestPermission()
    } catch {
      handleError(error)
    }
    authorizationStatus = await notificationService.authorizationStatus()
  }

  public func refreshAuthorizationStatus() async {
    authorizationStatus = await notificationService.authorizationStatus()
  }

  public func setSavedDecisionPush(_ value: Bool) async {
    await persist { $0.savedDecisionPush = value }
  }

  public func setSavedDecisionEmail(_ value: Bool) async {
    await persist { $0.savedDecisionEmail = value }
  }

  public func setEmailDigestEnabled(_ value: Bool) async {
    await persist { $0.emailDigestEnabled = value }
  }

  public func setDigestDay(_ value: DayOfWeek) async {
    await persist { $0.digestDay = value }
  }

  private func loadProfile() async -> ProfileState {
    do {
      guard let profile = try await userProfileRepository.fetch() else {
        return .failed(.unexpected("No user profile"))
      }
      return .loaded(Preferences(profile))
    } catch {
      if error.isCancellation || Task.isCancelled { return .loading }
      return .failed(error as? DomainError ?? .unexpected(error.localizedDescription))
    }
  }

  private func loadZoneCount() async -> Int? {
    do {
      return try await watchZoneRepository.loadAll().count
    } catch {
      return nil
    }
  }

  private func persist(_ change: (inout Preferences) -> Void) async {
    guard let previous = preferences else { return }
    error = nil
    var next = previous
    change(&next)
    profileState = .loaded(next)
    let generation = loadGeneration

    do {
      let updated = try await userProfileRepository.update(
        pushEnabled: next.pushEnabled,
        digestDay: next.digestDay,
        emailDigestEnabled: next.emailDigestEnabled,
        savedDecisionPush: next.savedDecisionPush,
        savedDecisionEmail: next.savedDecisionEmail
      )
      guard generation == loadGeneration else { return }
      profileState = .loaded(Preferences(updated))
    } catch {
      if generation == loadGeneration {
        profileState = .loaded(previous)
      }
      handleError(error)
    }
  }
}
