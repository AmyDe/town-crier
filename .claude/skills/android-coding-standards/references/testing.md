# Testing (reference)

Read when writing any test, fake, or fixture. TDD Red-Green-Refactor: the test exists before the implementation, fails for the right reason, then passes. ViewModels and domain rules are the primary units; everything they need is reachable through constructor-injected interfaces, which is why no mocking library is needed — or allowed.

## The stack

| Concern | Tool |
|---|---|
| Runner | JUnit 5 (Jupiter) on the JVM. `:domain` (`kotlin("jvm")`) just sets `useJUnitPlatform()`. **AGP modules do not run Jupiter tests by default** — without `testOptions { unitTests.all { it.useJUnitPlatform() } }` in the module's build script, the build goes green with zero tests executed. That wiring is mandatory in every Android module with tests. |
| Assertions | `kotlin.test` (`assertEquals`, `assertIs<T>`, `assertFailsWith`) — first-party, no DSL |
| Coroutines | `kotlinx-coroutines-test`: `runTest`, `TestDispatcher`s |
| Flow assertions | Turbine (`flow.test { awaitItem() … }`) |
| Android framework | **Nothing.** No Robolectric, no instrumentation in the unit loop. If a type can't be tested without Android, put the Android bit behind a domain interface and fake it. Real-device flows are verified on the emulator via mobile-mcp. |

Test names are backtick sentences describing behaviour, from the caller's point of view:

```kotlin
@Test
fun `deleting a zone removes it from the list`() = runTest { … }
```

Keep suites small and cut by behavioural concern — either one file per concern (`MapViewModelDebounceTest`) or one file per subject with JUnit 5 `@Nested inner class Load { … }` groupings; both are acceptable, an 800-line flat test class is not.

## Fakes: hand-written, state-based first

A fake implements the domain port with a real (in-memory) behaviour, so most assertions read from **state**, not interactions:

```kotlin
public class FakeWatchZoneRepository(
    public var stored: MutableList<WatchZone> = mutableListOf(),
) : WatchZoneRepository {
    public var zonesFailWith: DomainError? = null
    public var deleteFailWith: DomainError? = null
    public val deleteCalls: MutableList<WatchZoneId> = mutableListOf()

    override suspend fun zones(): List<WatchZone> {
        zonesFailWith?.let { throw it }
        return stored.toList()
    }

    override suspend fun delete(id: WatchZoneId) {
        deleteCalls += id
        deleteFailWith?.let { throw it }
        stored.removeAll { it.id == id }
    }
    // create and update follow the same shape
}
```

- Assert on outcomes (`assertEquals(emptyList(), fake.stored)`) wherever possible; keep `<method>Calls` recording lists only for interactions that *are* the behaviour under test (e.g. "does not call delete when confirmation is dismissed").
- A per-method `...FailWith` makes failure paths one line to arrange. Throwing real `DomainError` values keeps error-path tests honest.
- Fakes for domain ports live in `domain/src/testFixtures/` (the `java-test-fixtures` plugin), and `:data`, `:presentation` and `:app` tests depend on `testFixtures(project(":domain"))`. A fake used by one module only, such as `FakeHttpTransport` or `FakeCredentialsStore`, lives in that module's test source set.

## Fixtures: factory functions with default arguments

```kotlin
public fun aWatchZone(
    id: WatchZoneId = WatchZoneId("wz-1"),
    name: String = "Home",
    centre: Coordinate = aCoordinate(),
    radiusMetres: Double = 500.0,
    // ...
    boundary: WatchZoneBoundary? = null,
): WatchZone
```

Each test names only what it cares about: `aWatchZone(radiusMetres = 5_000.0)`. No builder classes, no static fixture catalogues. Fixtures sit beside the fakes. Previews cannot see them.

## Testing repositories

Build a real `ApiClient` over `FakeHttpTransport` and assert on the recorded request: method, path, query and **body**. A test that checks only the URL passes while the body is wrong. Assert every field that the server would clear if it went missing, including flags that are `true` and a custom-shape `boundary`.

## Testing ViewModels

ViewModels use `viewModelScope`, which targets `Dispatchers.Main` — swapped in tests by `MainDispatcherExtension` (in the `:presentation` test source set):

```kotlin
internal class MainDispatcherExtension :
    BeforeEachCallback,
    AfterEachCallback {
    override fun beforeEach(context: ExtensionContext) {
        Dispatchers.setMain(UnconfinedTestDispatcher())
    }

    override fun afterEach(context: ExtensionContext) {
        Dispatchers.resetMain()
    }
}
```

`UnconfinedTestDispatcher` executes eagerly, which suits state-machine tests (act, then assert the settled state) — but the eagerness trades away ordering fidelity: intermediate states are overwritten before anything can observe them, and launch-ordering bugs stay invisible. Any test asserting *intermediate* states or ordering must switch to `StandardTestDispatcher` + `advanceUntilIdle()` locally.

```kotlin
@ExtendWith(MainDispatcherExtension::class)
internal class WatchZoneListViewModelLoadTest {
    @Test
    fun `load shows the user's zones`() =
        runTest {
            val repository = FakeWatchZoneRepository(mutableListOf(aWatchZone()))
            val viewModel = WatchZoneListViewModel(repository, FeatureGate(SubscriptionTier.FREE))

            viewModel.load()

            assertEquals(listOf(aWatchZone()), viewModel.uiState.value.zones)
            assertNull(viewModel.uiState.value.error)
        }

    @Test
    fun `an offline load surfaces the error`() =
        runTest {
            val repository = FakeWatchZoneRepository().apply { zonesFailWith = DomainError.NetworkUnavailable }
            val viewModel = WatchZoneListViewModel(repository, FeatureGate(SubscriptionTier.FREE))

            viewModel.load()

            assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.error)
        }
}
```

Use Turbine when the *sequence* of emissions is the contract (loading → loaded), `uiState.value` when only the settled state matters — asserting intermediate states everywhere makes tests brittle against harmless refactors. Caveat for sequence tests: `StateFlow` **conflates** — under the eager Unconfined main dispatcher the `isLoading = true` emission is typically overwritten before any collector sees it. Observing a loading→loaded sequence needs `StandardTestDispatcher`, collection started (via Turbine) *before* the act, and stepping the scheduler; if an intermediate state still gets conflated away, assert the settled state instead of fighting the conflation.

## What not to test

- Compose layout and rendering: previews and emulator verification carry that.
- The Android SDK, OkHttp, or kotlinx.serialization themselves — test *your* mappers, parsers, and policies (`DotNetTimeParser` parsing, status-to-`DomainError` mapping, expiry with a fixed `Clock`).
- Trivial data classes and delegation-only code. A test that cannot fail for a real reason is noise.
