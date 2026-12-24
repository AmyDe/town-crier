plugins {
    `kotlin-dsl`
}

dependencies {
    testImplementation(platform(libs.junit.bom))
    testImplementation(libs.junit.jupiter)
    testRuntimeOnly(libs.junit.platform.launcher)
    testImplementation(kotlin("test"))
}

tasks.test {
    useJUnitPlatform()
}

gradlePlugin {
    plugins {
        register("releaseInputs") {
            id = "towncrier.release-inputs"
            implementationClass = "uk.towncrierapp.buildlogic.ReleaseInputsPlugin"
        }
    }
}
