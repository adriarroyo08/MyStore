package dev.mystore.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class UpdatesTest {
    private fun app(id: String, v: Long) = StoreApp(id, "p.$id", "phone", id.uppercase(), v, "", 0, "", "", "", "")

    @Test fun pendingOnlyInstalledAndOlder() {
        val apps = listOf(app("a", 5), app("b", 5), app("c", 5), app("d", 5))
        val installed = mapOf("a" to 4L, "b" to 5L, "c" to null, "d" to 1L)
        assertEquals(listOf("a", "d"), pendingUpdates(apps, installed).map { it.id })
    }

    @Test fun newSetDetection() {
        assertTrue(isNewSet(emptySet(), setOf("a:1")))
        assertTrue(isNewSet(setOf("a:1"), setOf("a:1", "b:2")))
        assertTrue(isNewSet(setOf("a:1"), setOf("a:2")))
        assertFalse(isNewSet(setOf("a:1", "b:2"), setOf("a:1")))
        assertFalse(isNewSet(setOf("a:1"), emptySet()))
    }

    @Test fun textListsLabels() {
        assertEquals("Workstation, PokePet", updatesText(listOf("Workstation", "PokePet")))
        assertEquals("3 apps: A, B, C", updatesText(listOf("A", "B", "C")))
    }

    @Test fun pendingRespectsBetaChannelWithoutDowngrading() {
        val json = """[{"id":"a-phone","package":"p.a","type":"phone","label":"A","versionCode":1,"versionName":"1.0",
            "apkUrl":"/p","beta":{"versionCode":2,"versionName":"2.0","apkUrl":"/b"}}]"""
        val stableApps = parseApps(json, "http://h", beta = false)
        val betaApps = parseApps(json, "http://h", beta = true)

        assertEquals(emptyList<StoreApp>(), pendingUpdates(stableApps, mapOf("a-phone" to 1L)))
        val updates = pendingUpdates(betaApps, mapOf("a-phone" to 1L))
        assertEquals(listOf(2L), updates.map { it.versionCode })
        assertEquals(emptyList<StoreApp>(), pendingUpdates(stableApps, mapOf("a-phone" to 2L)))
    }

    @Test fun pendingNeverOffersABetaTheDeviceCannotInstall() {
        val json = """[{"id":"a-phone","package":"p.a","type":"phone","label":"A","versionCode":1,"minSdk":26,
            "apkUrl":"/p","beta":{"versionCode":2,"minSdk":31,"notes":"notas beta","apkUrl":"/b"}}]"""
        val installed = mapOf("a-phone" to 1L)
        fun apps(beta: Boolean, sdk: Int) = parseApps(json, "http://h", beta, sdk)

        assertEquals(listOf(1L), apps(beta = true, sdk = 30).map { it.versionCode })
        assertEquals(emptyList<StoreApp>(), pendingUpdates(apps(beta = true, sdk = 30), installed))

        val offered = pendingUpdates(apps(beta = true, sdk = 31), installed).single()
        assertEquals(listOf(2L, "notas beta", "http://h/b"), listOf(offered.versionCode, offered.notes, offered.apkUrl))

        for (sdk in listOf(30, 31)) {
            assertEquals(listOf(1L), apps(beta = false, sdk = sdk).map { it.versionCode })
            assertEquals(emptyList<StoreApp>(), pendingUpdates(apps(beta = false, sdk = sdk), installed))
        }
    }
}
