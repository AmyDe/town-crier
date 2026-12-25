import Foundation
import Testing
import TownCrierDomain

@testable import TownCrierData

/// Runs one contract: the real API client over a stub transport that serves the
/// response golden, when the contract has one.
struct ContractHarness {
  let name: String
  let apiClient: URLSessionAPIClient
  let anonymousClient: AnonymousURLSessionAPIClient
  private let transport: StubHTTPTransport

  init(name: String) throws {
    let baseURL = try #require(URL(string: "https://api-dev.towncrierapp.uk"))
    let authService = SpyAuthenticationService()
    authService.currentSessionResult = .valid
    let transport = StubHTTPTransport()
    let responseFile = "\(name).response.json"
    if ContractGoldens.exists(responseFile) {
      transport.responses = [
        (try ContractGoldens.data(responseFile), httpResponse(url: baseURL, statusCode: 200))
      ]
    } else {
      transport.responses = [(Data(), httpResponse(url: baseURL, statusCode: 204))]
    }
    self.name = name
    self.transport = transport
    self.apiClient = URLSessionAPIClient(
      baseURL: baseURL, authService: authService, transport: transport)
    self.anonymousClient = AnonymousURLSessionAPIClient(baseURL: baseURL, transport: transport)
  }

  /// For a call that must follow another: serves one more empty success.
  func queueEmptyResponse() throws {
    let url = try #require(URL(string: "https://api-dev.towncrierapp.uk"))
    transport.responses.append((Data(), httpResponse(url: url, statusCode: 204)))
  }

  func response() throws -> ContractJSON {
    try ContractJSON(data: ContractGoldens.data("\(name).response.json"))
  }

  func requestGolden() throws -> ContractJSON {
    try ContractJSON(data: ContractGoldens.data("\(name).request.json"))
  }

  func sentBody() throws -> ContractJSON {
    let body = try #require(transport.requests.last?.httpBody)
    return try ContractJSON(data: body)
  }

  func expectSent(
    _ method: String,
    _ path: String,
    query: [String: String] = [:],
    preceding: Int = 0,
    sourceLocation: SourceLocation = #_sourceLocation
  ) throws {
    #expect(transport.requests.count == preceding + 1, sourceLocation: sourceLocation)
    let request = try #require(transport.requests.last, sourceLocation: sourceLocation)
    #expect(request.httpMethod == method, sourceLocation: sourceLocation)
    #expect(request.url?.path == path, sourceLocation: sourceLocation)
    let url = try #require(request.url, sourceLocation: sourceLocation)
    let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
    let sent = Dictionary(items.map { ($0.name, $0.value ?? "") }) { first, _ in first }
    #expect(sent == query, sourceLocation: sourceLocation)
    #expect(items.count == query.count, sourceLocation: sourceLocation)
  }

  func expectNoAuthorization(sourceLocation: SourceLocation = #_sourceLocation) {
    #expect(
      transport.requests.first?.value(forHTTPHeaderField: "Authorization") == nil,
      sourceLocation: sourceLocation)
  }

  /// Also holds the request golden, when there is one, to `null`.
  func expectNoBody(sourceLocation: SourceLocation = #_sourceLocation) throws {
    #expect(transport.requests.first?.httpBody == nil, sourceLocation: sourceLocation)
    if ContractGoldens.exists("\(name).request.json") {
      #expect(try requestGolden() == .null, sourceLocation: sourceLocation)
    }
  }

  func expectBodyMatchesGolden(sourceLocation: SourceLocation = #_sourceLocation) throws {
    let sent = try sentBody()
    let golden = try requestGolden()
    #expect(sent == golden, "sent \(sent), golden \(golden)", sourceLocation: sourceLocation)
  }
}

func contractTimestamp(_ string: String) throws -> Date {
  try #require(ISO8601DateFormatter().date(from: string))
}

func contractDay(_ day: String) throws -> Date {
  try contractTimestamp("\(day)T00:00:00Z")
}

func contractBoundary() throws -> WatchZoneBoundary {
  try WatchZoneBoundary(vertices: [
    Coordinate(latitude: 52.204, longitude: 0.118),
    Coordinate(latitude: 52.204, longitude: 0.126),
    Coordinate(latitude: 52.209, longitude: 0.126),
    Coordinate(latitude: 52.209, longitude: 0.118),
    Coordinate(latitude: 52.204, longitude: 0.118),
  ])
}
