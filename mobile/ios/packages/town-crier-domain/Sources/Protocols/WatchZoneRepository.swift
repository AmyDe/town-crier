/// Persists and retrieves the user's watch zones.
public protocol WatchZoneRepository: Sendable {
  func save(_ zone: WatchZone) async throws
  /// Updates the zone. `workFilter` decides whether the stored work filter
  /// changes: `.unchanged` sends neither key, `.set` replaces both lists.
  func update(_ zone: WatchZone, workFilter: WorkFilterUpdate) async throws
  func loadAll() async throws -> [WatchZone]
  func delete(_ id: WatchZoneId) async throws
}

extension WatchZoneRepository {
  public func update(_ zone: WatchZone) async throws {
    try await update(zone, workFilter: .unchanged)
  }
}
