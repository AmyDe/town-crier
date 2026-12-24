import Foundation

/// Reads the golden files shared with the API and Android tests.
enum ContractGoldens {
  struct Route: Decodable {
    struct Contract: Decodable {
      let name: String
      let clients: [String]
    }

    let method: String
    let path: String
    let contracts: [Contract]?
  }

  private static let directory: URL = {
    var url = URL(fileURLWithPath: #filePath)
    // Contract, Sources, town-crier-tests, ios, mobile, then the file name.
    for _ in 0..<6 {
      url.deleteLastPathComponent()
    }
    return url.appendingPathComponent("api-go/testdata/contract", isDirectory: true)
  }()

  static func routes() throws -> [Route] {
    try JSONDecoder().decode([Route].self, from: data("routes.json"))
  }

  /// Names of the contracts in `routes.json` that list the iOS client.
  static func iosContractNames() throws -> [String] {
    try routes()
      .flatMap { $0.contracts ?? [] }
      .filter { $0.clients.contains("ios") }
      .map(\.name)
  }

  static func exists(_ file: String) -> Bool {
    FileManager.default.fileExists(atPath: directory.appendingPathComponent(file).path)
  }

  static func data(_ file: String) throws -> Data {
    try Data(contentsOf: directory.appendingPathComponent(file))
  }
}
