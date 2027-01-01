plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.serialization)
}

android {
    namespace = "uk.towncrierapp.data"
    compileSdk = 36

    defaultConfig {
        minSdk = 26
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }

    testOptions {
        unitTests.all {
            it.useJUnitPlatform()
            val contractDir = rootProject.layout.projectDirectory.dir("../../api-go/testdata/contract")
            // Declared as an input so that editing only a golden reruns the tests.
            it.inputs
                .dir(contractDir)
                .withPropertyName("contractGoldens")
                .withPathSensitivity(PathSensitivity.RELATIVE)
            it.systemProperty("contract.dir", contractDir.asFile.absolutePath)
            val assetsDir = rootProject.layout.projectDirectory.dir("presentation/src/main/assets")
            it.inputs
                .dir(assetsDir)
                .withPropertyName("bundledAssets")
                .withPathSensitivity(PathSensitivity.RELATIVE)
            it.systemProperty("assets.dir", assetsDir.asFile.absolutePath)
        }
        unitTests.isIncludeAndroidResources = false
    }
}

kotlin {
    jvmToolchain(
        libs.versions.javaToolchain
            .get()
            .toInt(),
    )
    explicitApi()
}

dependencies {
    implementation(project(":domain"))

    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    implementation(libs.auth0)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.datastore.preferences)
    implementation(libs.play.billing.ktx)

    testImplementation(platform(libs.junit.bom))
    testImplementation(libs.junit.jupiter)
    testRuntimeOnly(libs.junit.platform.launcher)
    testImplementation(kotlin("test"))
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.turbine)
    testImplementation(libs.okhttp.mockwebserver)
    testImplementation(testFixtures(project(":domain")))
}
