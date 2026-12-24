# Workflow & Naming (reference)

Read when running build/test/lint, bootstrapping ktlint/detekt, editing the version catalog, or naming anything.

## Commands (run from `mobile/android/`)

Set the environment first. Gradle needs Temurin 21 (a newer JDK on the path breaks the daemon) and a UTF-8 locale (without one, test names with non-ASCII characters fail with `InvalidPathException`):

```bash
export JAVA_HOME=/Library/Java/JavaVirtualMachines/temurin-21.jdk/Contents/Home
export LANG=en_GB.UTF-8
```

```bash
./gradlew test                       # All JVM unit tests, every module, plus verifyModuleGraph
./gradlew ktlintFormat               # Auto-format (run before committing)
./gradlew ktlintCheck detekt         # Lint + static analysis, CI-blocking, zero findings
./gradlew :app:assembleDevDebug      # Debug build, dev flavour (emulator work)
./gradlew :app:assembleProdRelease   # Release build, prod flavour
```

The pre-commit gate for any Android bead: `ktlintFormat`, then `test ktlintCheck detekt :app:assembleDevDebug` all green. The `android-lint` and `android-build-test` PR-gate jobs run `ktlintCheck detekt` and `test :app:assembleDevDebug`; `android-release` runs `:app:bundleProdRelease` and `:app:lintProdRelease`.

**Type-resolution rules do not run.** CI runs the plain `detekt` task, which skips rules that need type resolution, including `SuspendFunSwallowedCancellation` and `SuspendFunWithFlowReturnType` in `detekt.yml`. Check for those by hand: rethrow `CancellationException`, and never return a `Flow` from a `suspend` function.

**JUnit 5 in Android modules.** AGP does not run Jupiter tests by default. Every Android module with tests needs `testOptions { unitTests.all { it.useJUnitPlatform() } }` (`:domain` calls `useJUnitPlatform()` on its test task). Without it the build is green and zero tests run.

Android commits carry no `Release-Note:` trailer until Android has its own release lane: `scripts/ios-release-notes.sh` reads trailers from every commit, so an Android note would reach iOS testers. The PR gate's `android-release-note-guard` accepts a conventional-commit PR title.

## Lint configs are skill assets

The canonical configs live in this skill and are copied into the project:

- `assets/.editorconfig` → `mobile/android/.editorconfig` — ktlint (`ktlint_official` code style, 120 cols, Compose function-naming carve-out).
- `assets/detekt.yml` → `mobile/android/detekt.yml` — applied with `buildUponDefaultConfig = true`, so the file holds only deliberate deviations. Philosophy matches `.golangci.yml`: bug-catching rules on (coroutines misuse, swallowed exceptions, forbidden imports enforcing the skill's bans), style-opinion rules off (ktlint owns formatting).

If a rule fires on genuinely correct code, prefer restructuring the code; a `@Suppress` needs a justifying comment and should be rare enough to stand out in review. Ratcheting a rule off happens in the skill's asset (with the reasoning), never ad-hoc per module — the asset is the source of truth and the project copy must not drift.

## Gradle discipline

- **Everything through the version catalog** (`gradle/libs.versions.toml`); exact versions pinned — no dynamic versions (`+`), no ranges. The Compose BOM is pinned like any other entry; ktlint/detekt plugin + CLI versions pinned (ruleset drift broke SwiftLint once — tc-6kdu; don't repeat it on Android).
- Build logic stays boring: Kotlin DSL, no custom plugins until at least two modules repeat the same block, no `buildSrc` speculation.
- `kotlin { explicitApi() }` on `:domain` and `:data` — mechanical enforcement of `internal`-by-default (see `architecture-and-modules.md`).
- New dependencies are an architectural decision, not a convenience — the Forbidden list in `SKILL.md` bans the usual suspects; anything else new warrants a line in the PR body saying why.

## Naming

| Thing | Convention | Example |
|---|---|---|
| Gradle modules | lowercase | `:domain`, `:data`, `:presentation`, `:app` |
| Packages | `uk.towncrierapp.<module>.<feature>`, lowercase, no underscores | `uk.towncrierapp.domain.watchzones` |
| Classes/interfaces | PascalCase; interfaces get the plain domain name, no `I` prefix | `WatchZoneRepository` |
| Implementations | named by what distinguishes them, never `Impl` | `ApiWatchZoneRepository`, `DataStoreOnboardingRepository`, `OkHttpTransport` |
| Composables | PascalCase noun (what it *is*, not what it does) | `StatusBadge`, `WatchZoneListScreen` |
| Functions/properties | camelCase; no `get` prefix on Kotlin properties | `val isLarge`, `fun deleteZone(zone)` |
| Constants | UPPER_SNAKE_CASE `const val`, top-level or companion | `MAX_VERTICES` |
| Backing property | leading underscore, private | `_uiState` / `uiState` |
| Fakes | `Fake` + port name; call-recording lists `<method>Calls` | `FakeWatchZoneRepository`, `deleteCalls` |
| Fixture factories | indefinite article + type | `aWatchZone()`, `aPlanningApplication()` |
| Test classes / names | `<Subject><Concern>Test`; backtick behaviour sentences | `MapViewModelDebounceTest` |
| DTOs | wire name + `Dto`, `internal` to `:data` | `WatchZoneDto` |
| Files | one primary type per file, named after it; small sealed families may share the parent's file | `WatchZone.kt` |
