package dev.mystore.core

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

// Catálogo cargado con "la última petición gana": una respuesta (o fallo) de una carga
// que ya fue superada por otra más reciente no toca el catálogo, el error ni el indicador.
class CatalogLoader(private val fetch: suspend (beta: Boolean) -> List<StoreApp>) {
    var apps by mutableStateOf<List<StoreApp>>(emptyList())
        private set
    var loading by mutableStateOf(false)
        private set
    var error by mutableStateOf<String?>(null)
        private set

    private var latest = 0

    // Fija el catálogo a mano (conexión nueva) e invalida las cargas en vuelo
    fun reset(newApps: List<StoreApp>) {
        latest++
        apps = newApps
        error = null
        loading = false
    }

    // `onLoaded` se ejecuta solo si esta carga sigue vigente tras publicar el catálogo
    suspend fun load(beta: Boolean, onLoaded: suspend () -> Unit = {}) {
        val mine = ++latest
        loading = true
        try {
            val result = fetch(beta)
            if (mine != latest) return
            apps = result
            error = null
            onLoaded()
        } catch (e: StoreException) {
            if (mine == latest) error = e.message
        } finally {
            if (mine == latest) loading = false
        }
    }
}
