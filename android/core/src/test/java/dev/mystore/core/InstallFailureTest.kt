package dev.mystore.core

import android.content.pm.PackageInstaller
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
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

    @Test
    fun soloAvisaDeLosErroresEnSegundoPlano() {
        val errores = listOf(
            PackageInstaller.STATUS_FAILURE,
            PackageInstaller.STATUS_FAILURE_BLOCKED,
            PackageInstaller.STATUS_FAILURE_CONFLICT,
            PackageInstaller.STATUS_FAILURE_INCOMPATIBLE,
            PackageInstaller.STATUS_FAILURE_INVALID,
            PackageInstaller.STATUS_FAILURE_STORAGE,
        )
        errores.forEach {
            assertTrue("auto $it", notifiesInstallFailure(it, auto = true))
            assertFalse("delante $it", notifiesInstallFailure(it, auto = false))
        }
    }

    @Test
    fun noAvisaDeExitoCancelacionNiConfirmacionPendiente() {
        listOf(
            PackageInstaller.STATUS_SUCCESS,
            PackageInstaller.STATUS_FAILURE_ABORTED,
            PackageInstaller.STATUS_PENDING_USER_ACTION,
        ).forEach { assertFalse("$it", notifiesInstallFailure(it, auto = true)) }
    }
}
