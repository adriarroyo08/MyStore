package dev.mystore.core

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CatalogLoaderTest {
    private fun app(v: Long, name: String, notes: String, url: String) =
        StoreApp("a", "p.a", "phone", "A", v, name, 0, "", notes, "", url)

    private val stable = listOf(app(1, "1.0", "notas estable", "http://s/stable.apk"))
    private val beta = listOf(app(2, "2.0-beta", "notas beta", "http://s/beta.apk"))

    // Cada petición queda retenida hasta que el test entrega su respuesta
    private class Gate {
        val pending = mutableListOf<Pair<Boolean, CompletableDeferred<List<StoreApp>>>>()
        val fetch: suspend (Boolean) -> List<StoreApp> = { b ->
            CompletableDeferred<List<StoreApp>>().also { pending += b to it }.await()
        }
    }

    private fun assertChannel(l: CatalogLoader, expected: List<StoreApp>, offersUpdate: Boolean) {
        assertEquals(expected, l.apps)
        val a = l.apps.single()
        assertEquals(expected.single().versionName, a.versionName)
        assertEquals(expected.single().notes, a.notes)
        assertEquals(expected.single().apkUrl, a.apkUrl)
        // con v1 instalada solo la beta ofrece v2
        assertEquals(offersUpdate, pendingUpdates(l.apps, mapOf("a" to 1L)).isNotEmpty())
        assertFalse(l.loading)
        assertNull(l.error)
    }

    @Test fun lateStableResponseDoesNotOverwriteBeta() = runBlocking {
        val g = Gate()
        val l = CatalogLoader(g.fetch)
        val first = async(start = CoroutineStart.UNDISPATCHED) { l.load(false) } // estable, retenida
        val second = async(start = CoroutineStart.UNDISPATCHED) { l.load(true) }  // beta, la última
        g.pending[1].second.complete(beta)
        second.await()
        g.pending[0].second.complete(stable) // llega tarde
        first.await()
        assertChannel(l, beta, offersUpdate = true)
    }

    @Test fun lateBetaResponseDoesNotOverwriteStable() = runBlocking {
        val g = Gate()
        val l = CatalogLoader(g.fetch)
        val first = async(start = CoroutineStart.UNDISPATCHED) { l.load(true) }
        val second = async(start = CoroutineStart.UNDISPATCHED) { l.load(false) }
        g.pending[1].second.complete(stable)
        second.await()
        g.pending[0].second.complete(beta)
        first.await()
        assertChannel(l, stable, offersUpdate = false)
    }

    @Test fun staleFailureKeepsNewCatalogAndLoadingIndicator() = runBlocking {
        val g = Gate()
        val l = CatalogLoader(g.fetch)
        val first = async(start = CoroutineStart.UNDISPATCHED) { l.load(false) }
        val second = async(start = CoroutineStart.UNDISPATCHED) { l.load(true) }
        g.pending[0].second.completeExceptionally(StoreException("sin red"))
        first.await()
        assertNull(l.error)           // el fallo obsoleto no se muestra
        assertTrue(l.loading)         // la petición vigente sigue en curso
        g.pending[1].second.complete(beta)
        second.await()
        assertChannel(l, beta, offersUpdate = true)
    }

    @Test fun currentFailureIsShown() = runBlocking {
        val g = Gate()
        val l = CatalogLoader(g.fetch)
        val job = async(start = CoroutineStart.UNDISPATCHED) { l.load(true) }
        g.pending[0].second.completeExceptionally(StoreException("sin red"))
        job.await()
        assertEquals("sin red", l.error)
        assertFalse(l.loading)
    }

    @Test fun staleLoadSkipsPostLoadWork() = runBlocking {
        val g = Gate()
        val l = CatalogLoader(g.fetch)
        var ran = 0
        val first = async(start = CoroutineStart.UNDISPATCHED) { l.load(false) { ran++ } }
        val second = async(start = CoroutineStart.UNDISPATCHED) { l.load(true) { ran += 10 } }
        g.pending[0].second.complete(stable)
        first.await()
        g.pending[1].second.complete(beta)
        second.await()
        assertEquals(10, ran)
    }
}
