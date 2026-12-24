# Architecture & Modules (reference)

Read when scaffolding a module or feature, wiring `AppGraph`, modelling a domain type, or deciding visibility and placement. The core (`SKILL.md`) states the rules; this file is the rationale and the shapes used in this codebase.

## Module graph

```
mobile/android/
├── settings.gradle.kts, gradle/libs.versions.toml   # version catalog, everything pinned
├── domain/          # pure Kotlin/JVM (`kotlin("jvm")`), zero Android dependencies
├── data/            # Android library: ApiClient, DTOs, DataStore, Auth0
├── presentation/    # Android library: Compose UI, ViewModels, design system
└── app/             # Android application: AppGraph, feature graphs, navigation graphs, manifest, flavours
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

**Visibility:** declare `internal` unless the type is deliberately part of the module's API. Domain entities and ports are; DTOs and mappers are not. Repository implementations are `public` only because the feature graphs in `:app` construct them.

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

`AppGraph` wires the shared core (HTTP, authentication, session, account data) and holds one graph per feature (`ApplicationsGraph`, `WatchZonesGraph`, `MapGraph`, ...). Android reaches it only through `AppPlatform` (a lazy `Context`, the preferences `DataStore`, the cache directory, credentials and the current Activity), so the whole graph builds in a JVM test.

```kotlin
internal class MapGraph(
    core: AppCore,
) {
    val preferencesStore: MapPreferencesStore =
        core.storage.accountStore(::DataStoreMapPreferencesStore) { clearLastSelectedZoneId() }
}
```

A graph builds its ports from `AppCore`: `apiClient`, `anonymousApiClient`, `storage`, `platform` and `options` (`Call.Factory`, process `CoroutineScope`, `Clock`). Resolve `core.platform.context.value` on first use, never while wiring.

ViewModels take plain constructor parameters. The `*NavGraph.kt` files supply them with `viewModel(factory = viewModelFactory { initializer { ... } })`, reading from `shell.appGraph`. No service locator, no ambient graph.

## Adding a feature

1. **Ports:** `<Feature>Graph.kt` in `:app`, plus one `val` for it in `AppGraph`. Later ports change only the graph file.
2. **Account data:** a store that holds it is built with `core.storage.accountStore(create) { erase() }`, and needs `object <StoreClassName>Seed : AccountSeed<StoreClassName>` in `app/src/test` (`AccountErasureTest` fails without it). A store of install settings uses `core.storage.deviceStore`. Account data held elsewhere (files, memory) registers with `core.storage.accountData.register { ... }`. Never build a DataStore of your own.
3. **Screens:** `<Feature>NavGraph.kt` with its routes and a `NavGraphBuilder.<feature>NavGraph(shell)` extension, plus one line in `ShellNavHost`. Further destinations stay in the feature's file. A new tab is one entry in the `tabs` list in `MainActivity`.
4. **Strings:** `presentation/src/main/res/values/strings_<feature>.xml`. A string that two features use goes in `strings.xml`.

`AppGraphSmokeTest` builds the graph with `testAppGraph(directory)`; add the new graph's ports to it.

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
