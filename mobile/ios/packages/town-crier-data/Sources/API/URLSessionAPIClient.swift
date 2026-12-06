import Foundation
import TownCrierDomain
import os

/// Foundation HTTP client that injects Auth0 bearer tokens and handles
/// common response parsing, error mapping, and token refresh on 401.
public final class URLSessionAPIClient: Sendable {
  private let baseURL: URL
  private let authService: AuthenticationService
  private let transport: HTTPTransport
  private let decoder: JSONDecoder
  private let encoder: JSONEncoder

  #if DEBUG
    private static let logger = Logger(subsystem: "uk.towncrierapp", category: "APIClient")
  #endif

  public init(
    baseURL: URL,
    authService: AuthenticationService,
    transport: HTTPTransport = URLSession.shared
  ) {
    self.baseURL = baseURL
    self.authService = authService
    self.transport = transport
    self.decoder = JSONDecoder()
    self.encoder = JSONEncoder()
  }

  public func request<T: Decodable & Sendable>(_ endpoint: APIEndpoint) async throws -> T {
    try await performRequest(endpoint).value
  }

  /// Performs a request and returns the decoded body alongside the opaque
  /// `X-Next-Cursor` continuation token from the response headers — `nil` when
  /// the header is absent (i.e. the last page). Auth, 401 token refresh, and
  /// HTTP status mapping are identical to ``request(_:)``.
  public func requestPaged<T: Decodable & Sendable>(
    _ endpoint: APIEndpoint
  ) async throws -> (value: T, nextCursor: String?) {
    let result: (value: T, response: HTTPURLResponse) = try await performRequest(endpoint)
    return (result.value, result.response.value(forHTTPHeaderField: "X-Next-Cursor"))
  }

  private func performRequest<T: Decodable & Sendable>(
    _ endpoint: APIEndpoint
  ) async throws -> (value: T, response: HTTPURLResponse) {
    #if DEBUG
      Self.logger.debug("▶ \(endpoint.method.rawValue) \(endpoint.path)")
    #endif

    guard let session = await authService.currentSession() else {
      #if DEBUG
        Self.logger.error("✗ No active session — currentSession() returned nil")
      #endif
      throw DomainError.sessionExpired
    }

    #if DEBUG
      let tokenPrefix = String(session.accessToken.prefix(20))
      Self.logger.debug("✓ Session found (token: \(tokenPrefix)…)")
    #endif

    do {
      return try await executeRequest(endpoint, accessToken: session.accessToken)
    } catch APIError.unauthorized {
      #if DEBUG
        Self.logger.warning("↻ Got 401 — refreshing token")
      #endif
      let refreshed: AuthSession
      do {
        refreshed = try await authService.refreshSession()
      } catch let error where error.isCancellation {
        throw error
      } catch let urlError as URLError {
        #if DEBUG
          Self.logger.error("✗ Token refresh failed (network): \(urlError.localizedDescription)")
        #endif
        throw DomainError.networkUnavailable
      } catch {
        #if DEBUG
          Self.logger.error("✗ Token refresh failed: \(error.localizedDescription)")
        #endif
        throw DomainError.sessionExpired
      }
      do {
        return try await executeRequest(endpoint, accessToken: refreshed.accessToken)
      } catch let error where error.isCancellation {
        throw error
      } catch let urlError as URLError {
        #if DEBUG
          Self.logger.error("✗ Retry URLError (network): \(urlError.localizedDescription)")
        #endif
        throw DomainError.networkUnavailable
      }
    } catch let error where error.isCancellation {
      throw error
    } catch let urlError as URLError {
      #if DEBUG
        Self.logger.error("✗ URLError (network): \(urlError.localizedDescription)")
      #endif
      throw DomainError.networkUnavailable
    }
  }

  /// Performs a request and returns the raw response body bytes without
  /// decoding. Auth, token refresh on 401, and HTTP status mapping are
  /// identical to `request(_:)`.
  public func requestData(_ endpoint: APIEndpoint) async throws -> Data {
    guard let session = await authService.currentSession() else {
      throw DomainError.sessionExpired
    }

    do {
      return try await executeRequestData(endpoint, accessToken: session.accessToken)
    } catch APIError.unauthorized {
      let refreshed: AuthSession
      do {
        refreshed = try await authService.refreshSession()
      } catch let error where error.isCancellation {
        throw error
      } catch is URLError {
        throw DomainError.networkUnavailable
      } catch {
        throw DomainError.sessionExpired
      }
      do {
        return try await executeRequestData(endpoint, accessToken: refreshed.accessToken)
      } catch let error where error.isCancellation {
        throw error
      } catch is URLError {
        throw DomainError.networkUnavailable
      }
    } catch let error where error.isCancellation {
      throw error
    } catch is URLError {
      throw DomainError.networkUnavailable
    }
  }

  // MARK: - Private

  private func executeRequestData(
    _ endpoint: APIEndpoint,
    accessToken: String
  ) async throws -> Data {
    let urlRequest = try buildRequest(endpoint, accessToken: accessToken)
    let (data, response) = try await transport.data(for: urlRequest)

    guard let httpResponse = response as? HTTPURLResponse else {
      throw APIError.serverError(statusCode: 0, message: "Invalid response")
    }

    try mapHTTPStatus(httpResponse.statusCode, data: data)
    return data
  }

  private func executeRequest<T: Decodable>(
    _ endpoint: APIEndpoint,
    accessToken: String
  ) async throws -> (value: T, response: HTTPURLResponse) {
    let urlRequest = try buildRequest(endpoint, accessToken: accessToken)

    #if DEBUG
      Self.logger.debug(
        "→ \(urlRequest.httpMethod ?? "?") \(urlRequest.url?.absoluteString ?? "?")")
    #endif

    let (data, response) = try await transport.data(for: urlRequest)

    guard let httpResponse = response as? HTTPURLResponse else {
      #if DEBUG
        Self.logger.error("✗ Response is not HTTPURLResponse")
      #endif
      throw APIError.serverError(statusCode: 0, message: "Invalid response")
    }

    #if DEBUG
      let statusCode = httpResponse.statusCode
      let bodyPreview = Self.logPreview(of: data, path: endpoint.path)
      Self.logger.debug("← HTTP \(statusCode) (\(data.count) bytes): \(bodyPreview)")
    #endif

    try mapHTTPStatus(httpResponse.statusCode, data: data)

    if T.self == EmptyResponse.self {
      // swiftlint:disable:next force_cast
      return (EmptyResponse() as! T, httpResponse)
    }

    do {
      return (try decoder.decode(T.self, from: data), httpResponse)
    } catch {
      #if DEBUG
        Self.logger.error("✗ Decoding failed: \(error.localizedDescription)")
      #endif
      throw APIError.decodingFailed(error.localizedDescription)
    }
  }

  // Webhook responses can carry the signing secret, which must never reach a log.
  static func logPreview(of data: Data, path: String) -> String {
    guard !path.hasPrefix("/v1/me/webhook") else { return "<redacted>" }
    return String(data: data.prefix(500), encoding: .utf8) ?? "<binary>"
  }

  private func buildRequest(
    _ endpoint: APIEndpoint,
    accessToken: String
  ) throws -> URLRequest {
    guard
      var components = URLComponents(
        url: baseURL.appendingPathComponent(endpoint.path),
        resolvingAgainstBaseURL: false
      )
    else {
      throw APIError.serverError(statusCode: 0, message: "Invalid URL components")
    }
    if let queryItems = endpoint.queryItems, !queryItems.isEmpty {
      components.queryItems = queryItems
    }

    guard let url = components.url else {
      throw APIError.serverError(statusCode: 0, message: "Invalid URL")
    }

    var request = URLRequest(url: url)
    request.httpMethod = endpoint.method.rawValue
    request.setValue("Bearer \(accessToken)", forHTTPHeaderField: "Authorization")
    request.setValue("application/json", forHTTPHeaderField: "Accept")

    if let body = endpoint.body {
      request.setValue("application/json", forHTTPHeaderField: "Content-Type")
      request.httpBody = try encoder.encode(body)
    }

    return request
  }

  private func mapHTTPStatus(_ statusCode: Int, data: Data) throws {
    switch statusCode {
    case 200...299:
      return
    case 401:
      throw APIError.unauthorized
    case 400:
      try mapBadRequest(data: data)
    case 403:
      try mapForbidden(data: data)
    case 404:
      throw APIError.notFound
    case 409:
      try mapConflict(data: data)
    case 429:
      try mapTooManyRequests(data: data)
    default:
      if statusCode >= 400 {
        let message = String(data: data, encoding: .utf8)
        throw APIError.serverError(statusCode: statusCode, message: message)
      }
    }
  }

  private func mapForbidden(data: Data) throws {
    let entitlementBody = try? decoder.decode(InsufficientEntitlementBody.self, from: data)
    if let body = entitlementBody, body.error == "insufficient_entitlement" {
      throw DomainError.insufficientEntitlement(required: body.required)
    }
    if let body = try? decoder.decode(ErrorCodeBody.self, from: data) {
      if body.error == "webhook_requires_pro" {
        throw DomainError.webhookRequiresPro
      }
      if body.error == "work_tags_require_pro" {
        throw DomainError.insufficientEntitlement(required: "pro")
      }
    }
    let message = String(data: data, encoding: .utf8)
    throw APIError.serverError(statusCode: 403, message: message)
  }

  private func mapBadRequest(data: Data) throws {
    if let body = try? decoder.decode(ErrorCodeBody.self, from: data) {
      if body.error == "boundary_too_large" {
        throw DomainError.invalidWatchZoneBoundaryTooLarge
      }
      if body.error == "work_tag_invalid" || body.error == "work_tag_group_invalid" {
        throw DomainError.workTagsOutOfDate
      }
      if body.error == "webhook_url_invalid" {
        throw DomainError.webhookURLInvalid
      }
      if body.error == "webhook_format_invalid" {
        throw DomainError.webhookFormatInvalid
      }
    }
    let message = String(data: data, encoding: .utf8)
    throw APIError.serverError(statusCode: 400, message: message)
  }

  private func mapConflict(data: Data) throws {
    if let body = try? decoder.decode(ErrorCodeBody.self, from: data) {
      if body.error == "zone_name_taken" {
        throw DomainError.watchZoneNameTaken
      }
      if body.error == "transaction_already_claimed" {
        throw DomainError.transactionAlreadyClaimed
      }
    }
    let message = String(data: data, encoding: .utf8)
    throw APIError.serverError(statusCode: 409, message: message)
  }

  private func mapTooManyRequests(data: Data) throws {
    let errorBody = try? decoder.decode(ErrorCodeBody.self, from: data)
    if errorBody?.error == "webhook_test_cooldown" {
      throw DomainError.webhookTestCooldown
    }
    let message = String(data: data, encoding: .utf8)
    throw APIError.serverError(statusCode: 429, message: message)
  }
}
