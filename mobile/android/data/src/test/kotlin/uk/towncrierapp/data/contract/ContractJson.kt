package uk.towncrierapp.data.contract

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.descriptors.StructureKind
import kotlinx.serialization.descriptors.elementNames
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/** JSON equality with numbers compared by value and an absent key distinct from an explicit null. */
internal fun jsonEquals(
    expected: JsonElement,
    actual: JsonElement,
): Boolean =
    when (expected) {
        is JsonObject -> {
            actual is JsonObject &&
                expected.keys == actual.keys &&
                expected.all { (key, value) -> jsonEquals(value, actual.getValue(key)) }
        }

        is JsonArray -> {
            actual is JsonArray &&
                expected.size == actual.size &&
                expected.indices.all { jsonEquals(expected[it], actual[it]) }
        }

        is JsonPrimitive -> {
            actual is JsonPrimitive && primitiveEquals(expected, actual)
        }
    }

private fun primitiveEquals(
    expected: JsonPrimitive,
    actual: JsonPrimitive,
): Boolean {
    if (expected is JsonNull || actual is JsonNull) return expected == actual
    if (expected.isString != actual.isString) return false
    val expectedNumber = expected.content.takeUnless { expected.isString }?.toBigDecimalOrNull()
    val actualNumber = actual.content.takeUnless { actual.isString }?.toBigDecimalOrNull()
    return if (expectedNumber != null && actualNumber != null) {
        expectedNumber.compareTo(actualNumber) == 0
    } else {
        expected.content == actual.content
    }
}

/**
 * Paths of the keys in [json] that [descriptor] has no property for, such as `zones[].paused`.
 * A `null` [descriptor] means nothing is read, so every top-level key is returned.
 */
@OptIn(ExperimentalSerializationApi::class)
internal fun unreadKeys(
    json: JsonElement,
    descriptor: SerialDescriptor?,
    path: String = "",
): Set<String> =
    when (json) {
        is JsonArray -> {
            json
                .flatMap { unreadKeys(it, descriptor?.getElementDescriptor(0), "$path[]") }
                .toSet()
        }

        is JsonObject -> {
            json.entries
                .flatMap { (key, value) ->
                    val keyPath = if (path.isEmpty()) key else "$path.$key"
                    when {
                        descriptor == null -> {
                            setOf(keyPath)
                        }

                        descriptor.kind == StructureKind.MAP -> {
                            unreadKeys(value, descriptor.getElementDescriptor(1), keyPath)
                        }

                        key in descriptor.elementNames -> {
                            val child = descriptor.getElementDescriptor(descriptor.getElementIndex(key))
                            unreadKeys(value, child, keyPath)
                        }

                        else -> {
                            setOf(keyPath)
                        }
                    }
                }.toSet()
        }

        is JsonPrimitive -> {
            emptySet()
        }
    }
