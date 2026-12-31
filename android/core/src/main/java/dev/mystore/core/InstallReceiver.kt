package dev.mystore.core

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.pm.PackageInstaller
import androidx.core.app.NotificationCompat
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update

// Estado compartido entre Installer y el receiver (mismo proceso)
internal val installStates = MutableStateFlow<Map<String, InstallState>>(emptyMap())

// Sesión de PackageInstaller y diálogo de confirmación pendientes por app
internal val sessionIds = java.util.concurrent.ConcurrentHashMap<String, Int>()
internal val confirmIntents = java.util.concurrent.ConcurrentHashMap<String, Intent>()

internal fun setInstallState(id: String, s: InstallState) = installStates.update { it + (id to s) }

// Android solo dice que hay conflicto; casi siempre es una app instalada con otra clave
internal fun installFailureMessage(code: Int, systemMessage: String): String =
    if (code == PackageInstaller.STATUS_FAILURE_CONFLICT) {
        "Conflicto con la app ya instalada (normalmente, otra firma). Desinstálala antes de instalar esta."
    } else {
        "No se pudo instalar ($code) $systemMessage".trim()
    }

// Con la app delante el error ya se ve en pantalla; en segundo plano solo lo cuenta una notificación
internal fun notifiesInstallFailure(status: Int, auto: Boolean): Boolean = auto && status !in setOf(
    PackageInstaller.STATUS_SUCCESS,
    PackageInstaller.STATUS_FAILURE_ABORTED,
    PackageInstaller.STATUS_PENDING_USER_ACTION,
)

class InstallReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val id = intent.getStringExtra(EXTRA_APP_ID) ?: return
        if (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, -999) != PackageInstaller.STATUS_PENDING_USER_ACTION) {
            sessionIds.remove(id)
            confirmIntents.remove(id)
        }
        when (val code = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, -999)) {
            PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                @Suppress("DEPRECATION")
                val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                if (confirm == null) {
                    setInstallState(id, InstallState.Failed("El sistema no mostró el instalador"))
                } else if (intent.getBooleanExtra(EXTRA_AUTO, false)) {
                    // Sin la app delante no se puede abrir el diálogo: se deja en una notificación
                    confirmIntents[id] = Intent(confirm)
                    setInstallState(id, InstallState.Idle)
                    notifyConfirm(context, id, intent.getStringExtra(EXTRA_LABEL) ?: id, confirm)
                } else {
                    confirmIntents[id] = Intent(confirm)
                    try {
                        context.startActivity(confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    } catch (e: Exception) {
                        setInstallState(id, InstallState.Failed("No se pudo abrir el instalador"))
                    }
                }
            }
            // Éxito o cancelado por el usuario: el botón vuelve a calcularse solo
            PackageInstaller.STATUS_SUCCESS, PackageInstaller.STATUS_FAILURE_ABORTED ->
                setInstallState(id, InstallState.Idle)
            else -> {
                val msg = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE).orEmpty()
                val error = installFailureMessage(code, msg)
                setInstallState(id, InstallState.Failed(error))
                if (notifiesInstallFailure(code, intent.getBooleanExtra(EXTRA_AUTO, false))) {
                    notifyFailure(context, id, intent.getStringExtra(EXTRA_LABEL) ?: id, error)
                }
            }
        }
    }

    private fun notifyConfirm(context: Context, id: String, label: String, confirm: Intent) {
        if (needsNotificationPermission(context)) return
        val nm = installsChannel(context)
        val tap = PendingIntent.getActivity(context, id.hashCode(), confirm.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        nm.notify(id.hashCode(), NotificationCompat.Builder(context, "installs")
            .setSmallIcon(R.drawable.ic_stat_update)
            .setContentTitle("Toca para instalar $label")
            .setContentText("Lista para instalar desde MyStore")
            .setContentIntent(tap).setAutoCancel(true).build())
    }

    // Etiqueta propia para no pisar la de confirmación; los reintentos reemplazan sin volver a sonar
    private fun notifyFailure(context: Context, id: String, label: String, error: String) {
        if (needsNotificationPermission(context)) return
        val nm = installsChannel(context)
        // La confirmación que hubiera de esta app ya no sirve
        nm.cancel(id.hashCode())
        val tap = context.packageManager.getLaunchIntentForPackage(context.packageName)?.let {
            PendingIntent.getActivity(context, id.hashCode(), it, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        }
        nm.notify("failed", id.hashCode(), NotificationCompat.Builder(context, "installs")
            .setSmallIcon(R.drawable.ic_stat_update)
            .setContentTitle("No se instaló $label")
            .setContentText(error)
            .setStyle(NotificationCompat.BigTextStyle().bigText(error))
            .setOnlyAlertOnce(true)
            .setContentIntent(tap).setAutoCancel(true).build())
    }

    private fun installsChannel(context: Context): NotificationManager =
        context.getSystemService(NotificationManager::class.java).also {
            it.createNotificationChannel(NotificationChannel("installs", "Instalaciones", NotificationManager.IMPORTANCE_HIGH))
        }

    companion object {
        const val EXTRA_APP_ID = "mystore.appId"
        const val EXTRA_LABEL = "mystore.label"
        const val EXTRA_AUTO = "mystore.auto"
    }
}
