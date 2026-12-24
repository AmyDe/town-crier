# Architecture & Modules (reference)

Read when scaffolding a module or feature, wiring `AppGraph`, modelling a domain type, or deciding visibility and placement. The core (`SKILL.md`) states the rules; this file is the rationale and the shapes used in this codebase.

## Module graph

```
mobile/android/
├── settings.gradle.kts, gradle/libs.versions.toml   # version catalog, everything pinned
├── domain/          # pure Kotlin/JVM (`kotlin("jvm")`), zero Android dependencies
├── data/            # Android library: ApiClient, DTOs, DataStore, Auth0
├── presentation/    # Android library: Compose UI, ViewModels, design system
└── app/             # Android application: AppGraph, navigation graphs, manifest, flavours
```

Allowed dependencies (anything not listed is a review flag):

| Module | May depend on |
|---|---|
| `:domain` | Kotlin stdlib, `kotlinx-coroutines-core`, `java.time`. No `android.*`, no `androidx.*`, no serialization, no HTTP. |
| `:data` | `:domain`, coroutines, OkHttp, kotlinx.serialization, DataStore, Auth0 SDK |
| `:presentation` | `:domain`, coroutines, Compose/Material 3, `androidx.lifecycle`, `androidx.activity`, `androidx.browser`, maps-compose, Play services maps. **Never `:data`.** |
| `:app` | everything; it is the only module that sees the whole graph, and it holds Navigation Compose |

`./gradlew test` runs `verifyModuleGraph`, which fails the build if `:presentation` can reach `:data`.

`:domain` is a plain `kotlin("jvm")` module so that the compiler enforces purity and its tests run without the Android toolchain. Repository interfaces live there and use `suspend`, which is why `kotlinx-coroutines-core` is a permitted dependency. minSdk is 26, so `java.time` needs no desugaring.

`:domain` and `:data` turn on `explicitApi()`, so an unmarked-public declaration is a compile error. `:presentation` does not (it fights Compose ergonomics); there, `internal` stays a review discipline.

## Package-by-feature

Inside each module, slice by feature, not by kind:

```
domain/src/main/kotlin/uk/towncrierapp/domain/
├── watchzones/      # WatchZone, WatchZoneId, WatchZoneBoundary, Postcode, WatchZoneRepository
├── applications/    # PlanningApplication, ApplicationStatus, PlanningApplicationRepository
├── subscriptions/   # SubscriptionTier, Entitlement, Quota, FeatureGate, SubscriptionTierCache
└── auth/            # AuthSession, AuthenticationService, DomainError
```

A feature package owns its entities, its ports and its rules. Promote a type to a shared package only when a second feature needs it.

**Visibility:** declare `internal` unless the type is deliberately part of the module's API. Domain entities and ports are; DTOs and mappers are not. Repository implementations are `public` only because `AppGraph` in `:app` constructs them.

## Domain modelling

Behaviour on the type, and two distinct validation channels:

```kotlin
@JvmInline
public value class WatchZoneId(
    public val value: String,
)

// Programmer-error invariants fail fast. Behaviour lives on the entity.
public data class WatchZone(
    public val id: WatchZoneId,
    public val name: String,
    public val centre: Coordinate,
    public val radiusMetres: Double,
    public val boundary: WatchZoneBoundary? = null,
    // ...
) {
    public val isLarge: Boolean
        get() = boundary?.let(LargeZone::isLarge) ?: LargeZone.isLarge(radiusMetres)

    init {
        require(name.isNotBlank()) { "watch zone name must not be blank" }
        require(radiusMetres > 0) { "radius must be > 0, was $radiusMetres" }
    }
}

// Expected outcomes the caller must handle are a sealed result, not an exception.
public sealed interface WatchZoneBoundaryResult {
    public data class Valid(public val boundary: WatchZoneBoundary) : WatchZoneBoundaryResult
    public data object SelfIntersecting : WatchZoneBoundaryResult
    // ...
}
```

`require`/`check` are for conditions that indicate a bug. Sealed hierarchies (or a nullable return, as `Postcode.parse` does) are for outcomes that are part of the feature's contract.

A response that breaks a `require` must not take down a whole list: `ApiWatchZoneRepository.zones()` drops the one bad row.

## Composition root

`AppGraph` wires the graph in one place. `TownCrierApplication.onCreate` builds it once and passes in the Android-touching leaves as their interfaces, grouped in `AndroidLeaves`, `PreferenceStores` and `SettingsLeaves`, so `AppGraph` itself can be constructed in a JVM test.

```kotlin
private val apiClient =
    ApiClient(
        baseUrl = baseUrl,
        transport = transport,
        authService = authenticationService,
        enableDebugLogging = options.enableDebugLogging,
    )

public val watchZoneRepository: WatchZoneRepository = ApiWatchZoneRepository(apiClient)
```

`AppGraphOptions` carries the `Call.Factory`, the process `CoroutineScope` and the `Clock`.

ViewModels take plain constructor parameters. The `*NavGraph.kt` files supply them with `viewModel(factory = viewModelFactory { initializer { ... } })`, reading from `AppGraph`. No service locator, no ambient graph.

`AppGraphSmokeTest` constructs the graph with fakes, so wiring drift fails in `./gradlew test` and not on first launch. Keep it green and add every new port to it.

## Where things go

| Thing | Module | Notes |
|---|---|---|
| Entity, value class, sealed outcome | `:domain` | behaviour on the type |
| Repository interface (port) | `:domain` | consumer vocabulary, domain types only |
| `DomainError` cases | `:domain` | thrown by `:data`, caught by `:presentation`; only `:domain` is visible to both |
| Repository implementation | `:data` | named `Api*`, `DataStore*` |
| DTO and mapper | `:data` | `internal`; domain never sees a DTO |
| ViewModel, UiState, composable | `:presentation` | depends on `:domain` ports only |
| Design system component | `:presentation` | see the `design-language` skill |
| Wiring, navigation graphs, flavours, manifest, Android services | `:app` | the only all-seeing module |
