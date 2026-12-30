package dev.mystore.core

import android.content.pm.PackageInstaller
import org.junit.Assert.assertEquals
import org.junit.Test

class InstallFailureTest {
    @Test
    fun conflictoExplicaQueHayQueDesinstalar() {
        assertEquals(
            "Conflicto con la app ya instalada (normalmente, otra firma). Desinstálala antes de instalar esta.",
            installFailureMessage(PackageInstaller.STATUS_FAILURE_CONFLICT, "INSTALL_FAILED_UPDATE_INCOMPATIBLE"),
        )
    }

    @Test
    fun otroErrorConservaCodigoYMensajeDelSistema() {
        assertEquals(
            "No se pudo instalar (6) sin espacio",
            installFailureMessage(PackageInstaller.STATUS_FAILURE_STORAGE, "sin espacio"),
        )
        assertEquals("No se pudo instalar (1)", installFailureMessage(PackageInstaller.STATUS_FAILURE, ""))
    }
}
