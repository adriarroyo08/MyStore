package dev.mystore.core

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ModelsTest {
    @Test fun actionForStates() {
        assertEquals(AppAction.INSTALL, actionFor(5, null))
        assertEquals(AppAction.UPDATE, actionFor(5, 4))
        assertEquals(AppAction.OPEN, actionFor(5, 5))
        assertEquals(AppAction.OPEN, actionFor(5, 6))
    }

    @Test fun summaryIsFirstNonBlankLine() {
        val a = StoreApp("i", "p", "phone", "L", 1, "1", 0, "\n  Hola mundo \nmás", "", "", "")
        assertEquals("Hola mundo", a.summary)
        assertEquals("", a.copy(description = "").summary)
    }

    @Test fun normalizesUrls() {
        assertEquals("https://tienda.com", normalizeStoreUrl("tienda.com/"))
        assertEquals("http://192.168.1.2:8080", normalizeStoreUrl("http://192.168.1.2:8080"))
        assertNull(normalizeStoreUrl("ftp://x"))
        assertNull(normalizeStoreUrl(""))
    }

    @Test fun parsesApps() {
        val json = """[{"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":3,
            "versionName":"1.2","minSdk":30,"size":100,"description":"d","notes":"n","hasIcon":true,
            "updatedAt":"x","iconUrl":"/api/apps/a-phone/icon","apkUrl":"/api/apps/a-phone/apk"}]"""
        val a = parseApps(json, "http://h:8080").single()
        assertEquals("http://h:8080/api/apps/a-phone/icon", a.iconUrl)
        assertEquals("http://h:8080/api/apps/a-phone/apk", a.apkUrl)
        assertEquals("a", a.pkg)
        assertEquals(3L, a.versionCode)
    }

    @Test fun parsesScreenshots() {
        val j = """[{"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":1,"updatedAt":"2026-10-27T10:00:00Z",
            "screenshots":["/api/apps/a-phone/screenshots/0","/api/apps/a-phone/screenshots/1"]},
            {"id":"b","package":"b","type":"phone","label":"B","versionCode":1}]"""
        val (a, b) = parseApps(j, "http://h:8080")
        assertEquals(listOf("http://h:8080/api/apps/a-phone/screenshots/0", "http://h:8080/api/apps/a-phone/screenshots/1"), a.screenshots)
        assertEquals("2026-10-27T10:00:00Z", a.updatedAt)
        assertEquals(emptyList<String>(), b.screenshots)
    }

    @Test fun searchIgnoresCaseAndAccents() {
        val app = StoreApp("c", "dev.cam", "phone", "Cámara", 1, "1", 1, "", "", "", "")
        assertEquals(listOf(app), listOf(app).search("camara"))
        assertEquals(listOf(app), listOf(app).search("DEV.CAM"))
        assertEquals(emptyList<StoreApp>(), listOf(app).search("zzz"))
    }

    @Test fun searchAlsoMatchesCategoryAndDescriptionAfterNames() {
        fun app(id: String, label: String, desc: String = "", cat: String = "") =
            StoreApp(id, "dev.$id", "phone", label, 1, "1", 1, desc, "", "", "", category = cat)
        val podcasts = app("p", "Escucha", desc = "Tus pódcast sin anuncios")
        val juego = app("j", "Tetrix", cat = "Juegos")
        val pod = app("x", "Podcast Addict")
        val apps = listOf(podcasts, juego, pod)
        assertEquals(listOf(juego), apps.search("juegos"))
        // primero el que lo lleva en el nombre, luego el de la descripción
        assertEquals(listOf(pod, podcasts), apps.search("podcast"))
    }

    @Test fun parsesVersionsAndBuildsInstallableCopy() {
        val j = """[{"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":3,"apkUrl":"/api/apps/a-phone/apk",
            "versions":[{"versionCode":2,"versionName":"1.1","notes":"n","size":7,"updatedAt":"2026-10-01T10:00:00Z",
            "apkUrl":"/api/apps/a-phone/versions/2/apk"}]},
            {"id":"b","package":"b","type":"phone","label":"B","versionCode":1,"versions":null}]"""
        val (a, b) = parseApps(j, "http://h")
        val v = a.versions.single()
        assertEquals(StoreVersion(2, "1.1", "n", 7, "2026-10-01T10:00:00Z", "http://h/api/apps/a-phone/versions/2/apk"), v)
        assertEquals(emptyList<StoreVersion>(), b.versions)
        val old = a.asVersion(v)
        assertEquals(listOf("a-phone", "a", "1.1", "http://h/api/apps/a-phone/versions/2/apk"), listOf(old.id, old.pkg, old.versionName, old.apkUrl))
        assertEquals(listOf(2L, 7L), listOf(old.versionCode, old.size))
    }

    @Test fun hidesAppsThatNeedANewerAndroid() {
        val j = """[{"id":"a","package":"a","type":"watch","label":"A","versionCode":1,"minSdk":30},
            {"id":"b","package":"b","type":"watch","label":"B","versionCode":1,"minSdk":34},
            {"id":"c","package":"c","type":"watch","label":"C","versionCode":1}]"""
        assertEquals(listOf("a", "c"), parseApps(j, "", sdk = 33).map { it.id })
        assertEquals(3, parseApps(j, "").size)
    }

    // Una app con estable v1 y beta v2; betaMin = null imita a un servidor antiguo, que no envía beta.minSdk
    private fun channels(stableMin: Int, betaMin: Int?, sdk: Int, beta: Boolean = true): StoreApp? {
        val min = betaMin?.let { ""","minSdk":$it""" }.orEmpty()
        val j = """[{"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":1,"minSdk":$stableMin,
            "apkUrl":"/apk","versions":[{"versionCode":0}],
            "beta":{"versionCode":2,"notes":"notas beta","apkUrl":"/beta/apk"$min}}]"""
        return parseApps(j, "http://h", beta, sdk).singleOrNull()
    }

    // versionCode ofrecido y los del historial
    private fun StoreApp?.offer() = this?.let { it.versionCode to it.versions.map { v -> v.versionCode } }

    @Test fun bothChannelsCompatibleOfferBetaWithStableInHistory() {
        assertEquals(2L to listOf(1L, 0L), channels(26, 31, sdk = 31).offer())
    }

    @Test fun incompatibleBetaLeavesTheStableAsIfThereWereNone() {
        val app = channels(26, 31, sdk = 30)!!
        assertEquals(1L to listOf(0L), app.offer())
        assertEquals("http://h/apk", app.apkUrl)
        assertEquals(channels(26, 31, sdk = 30, beta = false), app)
    }

    @Test fun incompatibleStableOffersBetaWithoutStableInHistory() {
        assertEquals(2L to listOf(0L), channels(31, 26, sdk = 30).offer())
    }

    @Test fun appWithoutCompatibleChannelIsHidden() {
        assertEquals(null, channels(31, 33, sdk = 30))
    }

    @Test fun betaWithoutMinSdkUsesTheStableOne() {
        assertEquals(2L to listOf(1L, 0L), channels(26, null, sdk = 30).offer())
        assertEquals(null, channels(31, null, sdk = 30))
    }

    @Test fun minSdkEqualToDeviceLevelIsCompatible() {
        assertEquals(2L to listOf(1L, 0L), channels(30, 30, sdk = 30).offer())
        assertEquals(1L to listOf(0L), channels(30, 31, sdk = 30).offer())
        assertEquals(2L to listOf(0L), channels(31, 30, sdk = 30).offer())
    }

    @Test fun onlyStableCountsWithBetasOff() {
        assertEquals(1L to listOf(0L), channels(26, 31, sdk = 31, beta = false).offer())
        assertEquals(null, channels(31, 26, sdk = 30, beta = false))
    }

    @Test fun notesFollowEachVersionAcrossChannelChanges() {
        val longNotes = "Inicio " + "detalle ".repeat(80) + "fin"
        val json = """[{"id":"a","package":"test.a","type":"phone","label":"A",
            "versionCode":2,"notes":"estable",
            "versions":[{"versionCode":1,"notes":"$longNotes"}],
            "beta":{"versionCode":3}}]"""
        fun notes(beta: Boolean) = parseApps(json, "http://h", beta).single().let { app ->
            listOf(app.notes) + app.versions.map { it.notes }
        }
        assertEquals(listOf("estable", longNotes), notes(false))
        assertEquals(listOf("", "estable", longNotes), notes(true))
        assertEquals(listOf("estable", longNotes), notes(false))
    }

    @Test fun betaReplacesStableOnlyWhenWanted() {
        val j = """[{"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":3,"versionName":"1.2","notes":"estable",
            "size":9,"updatedAt":"2026-10-01T10:00:00Z","apkUrl":"/api/apps/a-phone/apk",
            "beta":{"versionCode":4,"versionName":"1.3","notes":"prueba","size":10,"updatedAt":"2026-11-01T10:00:00Z",
            "apkUrl":"/api/apps/a-phone/beta/apk"}}]"""
        val stable = parseApps(j, "http://h").single()
        assertEquals(listOf(3L, "1.2", "http://h/api/apps/a-phone/apk"), listOf(stable.versionCode, stable.versionName, stable.apkUrl))
        val beta = parseApps(j, "http://h", beta = true).single()
        assertEquals(listOf(4L, "1.3 beta", "prueba", 10L, "http://h/api/apps/a-phone/beta/apk"),
            listOf(beta.versionCode, beta.versionName, beta.notes, beta.size, beta.apkUrl))
        // la estable queda en el historial para poder volver a ella
        assertEquals(StoreVersion(3, "1.2", "estable", 9, "2026-10-01T10:00:00Z", "http://h/api/apps/a-phone/apk", isCurrentStable = true), beta.versions.single())
    }

    @Test fun onlyStableMovedByBetaIsMarked() {
        val json = """[
            {"id":"a","package":"a","type":"phone","label":"A","versionCode":2,"notes":"estable",
                "versions":[{"versionCode":1,"notes":"anterior"}],"beta":{"versionCode":3,"notes":"beta"}},
            {"id":"b","package":"b","type":"phone","label":"B","versionCode":2,
                "versions":[{"versionCode":1}]}
        ]"""
        val (app, withoutBeta) = parseApps(json, "http://h", beta = true)
        assertEquals(listOf("estable" to true, "anterior" to false), app.versions.map { it.notes to it.isCurrentStable })
        assertEquals(false, withoutBeta.versions.single().isCurrentStable)
        assertEquals(false, parseApps(json, "http://h").first().versions.single().isCurrentStable)
    }

    @Test fun betaEdgeCasesPreserveVersionNameNotesAndAppsWithoutBeta() {
        val j = """[
            {"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":3,"versionName":"1.2","notes":"estable",
                "apkUrl":"/api/apps/a-phone/apk",
                "beta":{"versionCode":4,"versionName":"1.3-Beta","notes":"","apkUrl":"/api/apps/a-phone/beta/apk"}},
            {"id":"b-phone","package":"b","type":"phone","label":"B","versionCode":5,"versionName":"2.0","notes":"solo estable",
                "apkUrl":"/api/apps/b-phone/apk",
                "beta":{"versionCode":6,"versionName":"2.1 BETA","notes":"con notas","apkUrl":"/api/apps/b-phone/beta/apk"}},
            {"id":"c-phone","package":"c","type":"phone","label":"C","versionCode":2,"versionName":"1.0","notes":"sin beta",
                "apkUrl":"/api/apps/c-phone/apk"}
        ]"""
        val (a, b, c) = parseApps(j, "http://h", beta = true)
        assertEquals("1.3-Beta", a.versionName)
        assertEquals("", a.notes)
        assertEquals("estable", a.versions.first().notes)

        assertEquals("2.1 BETA", b.versionName)
        assertEquals("con notas", b.notes)

        assertEquals(2L, c.versionCode)
        assertEquals("1.0", c.versionName)
        assertEquals("sin beta", c.notes)
        assertEquals("http://h/api/apps/c-phone/apk", c.apkUrl)
        assertEquals(emptyList<StoreVersion>(), c.versions)
    }

    @Test fun asVersionRestoresStableFromBetaFirstHistoryEntry() {
        val j = """[{"id":"a-phone","package":"a","type":"phone","label":"A","versionCode":2,"versionName":"1.1","notes":"notas estables",
            "size":9,"updatedAt":"2026-10-01T10:00:00Z","apkUrl":"/api/apps/a-phone/apk",
            "versions":[{"versionCode":1,"versionName":"1.0","notes":"anterior","size":8,"updatedAt":"2026-09-01T10:00:00Z",
                "apkUrl":"/api/apps/a-phone/versions/1/apk"}],
            "beta":{"versionCode":3,"versionName":"1.2","notes":"notas beta","size":10,"updatedAt":"2026-11-01T10:00:00Z",
                "apkUrl":"/api/apps/a-phone/beta/apk"}}]"""
        val betaApp = parseApps(j, "http://h", beta = true).single()
        val restored = betaApp.asVersion(betaApp.versions.first())
        assertEquals(2L, restored.versionCode)
        assertEquals("1.1", restored.versionName)
        assertEquals("notas estables", restored.notes)
        assertEquals("http://h/api/apps/a-phone/apk", restored.apkUrl)
    }
}
