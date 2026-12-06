/// How a watch zone update treats the work filter.
public enum WorkFilterUpdate: Equatable, Sendable {
  /// Leave the stored filter alone.
  case unchanged
  /// Replace the stored filter. Empty arrays clear it.
  case set(tags: [String], groups: [String])
}
