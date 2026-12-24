# Data Access (reference)

Read when the bead touches the `ApiClient`, DTOs and serialization, DataStore or a repository implementation.

## The wire contract

The contract is what the Go API does (`api-go/internal/<feature>/`) and what the iOS repositories send and read (`mobile/ios/packages/town-crier-data/Sources/`). Read both for the endpoint you are changing. GH#1584 appendix K lists the known gaps. Do not copy a request shape from an existing Android repository without checking it.

## The ApiClient: hand-rolled, one place

There is no Retrofit. `ApiClient` owns, in one visible place: base URL and headers, bearer token, the single 401 refresh and retry, the `X-Next-Cursor` header and status-to-`DomainError` mapping.

- Repositories build an `ApiEndpoint` (`get`, `post`, `put`, `patch`, `delete`) and call `request` (decoded body), `requestPaged` (decoded body plus cursor) or `requestBytes` (no body to decode).
- The transport seam is `HttpTransport`. `OkHttpTransport` implements it over `Call.Factory` and bridges OkHttp's callbacks to coroutines with cancellation wired through. Tests use `FakeHttpTransport`. Do not add a second seam or a second bridge.
- The 401 retry stays explicit in `ApiClient`. Don't move it into an OkHttp `Authenticator`.
- Errors come out as `DomainError`: no session or a second 401 is `SessionExpired`; `IOException` is `NetworkUnavailable`; 404 is `NotFound`; a 403 with `error: "insufficient_entitlement"` is `InsufficientEntitlement`; any other status of 400 or above is `ServerError(status, body)`; an undecodable body is `Unexpected`.
- A feature that needs to tell statuses or body codes apart maps them to a `DomainError` case, as `ApiWatchZoneRepository` does for the create quota. Add the case to `DomainError` and handle it in every exhaustive `when`.
- Reading and decoding a body blocks. New code that does either must run it on an injected dispatcher.

## Requests with no session

`AnonymousApiClient` serves endpoints that need no session (version config today). It sends no `Authorization` header, never retries and never expires the session: a 401 is a `ServerError`. Other failures map as in `ApiClient`, and both share the request building and response reading in `HttpExchange.kt`. Never make the session optional in `ApiClient`.

## DTOs and kotlinx.serialization

- DTOs are `@Serializable`, `internal` to `:data`, named `*Dto` and shaped like the wire. Each has an explicit mapper (`internal fun WatchZoneDto.toDomain(): WatchZone`). The domain never sees a DTO.
- `Json { ignoreUnknownKeys = true }` everywhere: a new server field must never crash a shipped app.
- **Request DTO properties have no defaults.** The default `Json` omits any property equal to its default, so a flag that is `true` by default never reaches the server, which reads it as `false`. Give every request property a value at the call site. If the contract needs a key left out, do that deliberately and assert its absence in a test.
- **Dates cross the wire as `String`** and are parsed per field in the mappers with `DotNetTimeParser.parse` (timestamps) or `DotNetTimeParser.parseDate` (`yyyy-MM-dd`). No global date serializer, and no second parser.

## Repositories

- Interface in `:domain`, speaking domain types. Implementation in `:data`, named for what distinguishes it (`ApiWatchZoneRepository`).
- Repository functions are `suspend`. They do not launch coroutines and do not cache.

```kotlin
public class ApiWatchZoneRepository(
    private val apiClient: ApiClient,
    private val json: Json = Json { ignoreUnknownKeys = true },
) : WatchZoneRepository {
    override suspend fun update(zone: WatchZone) {
        val body = json.encodeToString(UpdateWatchZoneRequestDto.serializer(), zone.toUpdateRequestDto())
        apiClient.requestBytes(ApiEndpoint.patch("/v1/me/watch-zones/${zone.id.value}", body = body))
    }
}
```

An update must send every field the server would otherwise clear. A custom-shape zone's `boundary` has to survive an edit that does not touch the shape.

## Local persistence: DataStore only

- Persistent state is deliberately tiny: device latches, preferences, review-prompt state, cached tier, appearance. Each sits behind a small domain port (`OnboardingRepository`, `AppearanceStore`), implemented in `:data` over Preferences DataStore (`DataStoreOnboardingRepository`, `DataStoreAppearanceStore`).
- **No offline cache.** Lists reload from the API on every appearance.
- If a bead seems to need more persistence than this, stop and flag it. "Add Room" is an architecture change.
