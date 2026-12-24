import Foundation
import Testing

/// A parsed JSON document that keeps `null`, booleans and numbers distinct,
/// which `NSDictionary` equality does not.
enum ContractJSON: Equatable, Decodable {
  case null
  case bool(Bool)
  case number(Double)
  case string(String)
  case array([ContractJSON])
  case object([String: ContractJSON])

  init(from decoder: any Decoder) throws {
    let container = try decoder.singleValueContainer()
    if container.decodeNil() {
      self = .null
    } else if let value = try? container.decode(Bool.self) {
      self = .bool(value)
    } else if let value = try? container.decode(Double.self) {
      self = .number(value)
    } else if let value = try? container.decode(String.self) {
      self = .string(value)
    } else if let value = try? container.decode([ContractJSON].self) {
      self = .array(value)
    } else {
      self = .object(try container.decode([String: ContractJSON].self))
    }
  }

  init(data: Data) throws {
    self = try JSONDecoder().decode(ContractJSON.self, from: data)
  }

  subscript(key: String) -> ContractJSON? {
    guard case .object(let members) = self else { return nil }
    return members[key]
  }

  var elements: [ContractJSON] {
    guard case .array(let elements) = self else { return [] }
    return elements
  }

  func removing(_ key: String) -> ContractJSON {
    guard case .object(var members) = self else { return self }
    members[key] = nil
    return .object(members)
  }
}

/// Fails unless the object's keys are exactly those the client reads plus those
/// it knowingly ignores, so a key added to a response golden is noticed.
func expectKeys(
  _ json: ContractJSON?,
  read: Set<String>,
  ignored: Set<String> = [],
  sourceLocation: SourceLocation = #_sourceLocation
) {
  guard case .object(let members) = json else {
    Issue.record("Expected a JSON object", sourceLocation: sourceLocation)
    return
  }
  let actual = Set(members.keys)
  let known = read.union(ignored)
  #expect(
    actual == known,
    """
    unknown keys: \(actual.subtracting(known).sorted()), \
    missing keys: \(known.subtracting(actual).sorted())
    """,
    sourceLocation: sourceLocation
  )
}
