// The Android player: ExoPlayer playing what the local server of Go's Web
// serves, with Widevine through MediaDrm decrypting it: what the page's EME
// does on desktops. Go drives it through mygo.Native("vinylplayer") and hears
// it through the "event" plugin events, the events the page sends to /event.
//
// A MediaSession of the same player puts what plays in the system's media
// panel — the media notification, the lock screen, the headset's buttons —
// with a MediaSessionService so the notification and the playback outlive
// the screen being off. The session reads the track's metadata from the
// player, and next and previous are commands of the app's queue: they go
// back to Go as "command" events.

package dev.mygo

import android.Manifest
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Handler
import android.os.Looper
import android.util.Base64
import android.util.Log
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.ForwardingPlayer
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.drm.DefaultDrmSessionManager
import androidx.media3.exoplayer.drm.DrmSessionManagerProvider
import androidx.media3.exoplayer.drm.ExoMediaDrm
import androidx.media3.exoplayer.drm.FrameworkMediaDrm
import androidx.media3.exoplayer.drm.HttpMediaDrmCallback
import androidx.media3.exoplayer.hls.HlsMediaSource
import androidx.media3.exoplayer.source.MediaSource
import androidx.media3.exoplayer.source.ProgressiveMediaSource
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

@OptIn(UnstableApi::class)
class VinylPlayerPlugin : MyGoPlugin {
    private val main = Handler(Looper.getMainLooper())
    private var player: ExoPlayer? = null
    private var forwarder: Forwarder? = null
    private var session: MediaSession? = null
    private var gen = 0 // the track Go loaded last
    private var epoch = 0 // bumped when a load is gone by: the old one's thread stops there
    private var sourceReady = false
    private var wantPlay = false
    private var pendingSeekMs = -1L
    private var volume = 1.0f
    private var rate = 1.0f
    private var endSeq = 0
    private var tick: Runnable? = null
    private var metadata: MediaMetadata = MediaMetadata.EMPTY
    private var askedNotification = false

    // What the MediaSession puts on the forwarding player, to tell it the
    // metadata changed: ForwardingPlayer's own contract allows overriding
    // addListener to hear events, and fire them.
    private val forwardListeners = ArrayList<Player.Listener>()

    private fun log(s: String) {
        Log.i(TAG, s)
    }

    private fun emit(g: Int, type: String, t: Double = 0.0, msg: String = "", seq: Int = 0) {
        PluginHost.emit(
            PLUGIN, "event",
            JSONObject().put("gen", g).put("type", type).put("t", t).put("msg", msg).put("seq", seq),
        )
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        try {
            when (method) {
                "load" -> load(args)
                "play" -> play(args.optInt("gen", gen))
                "pause" -> pause(args.optInt("gen", gen))
                "seek" -> seek(args.optInt("gen", gen), args.optLong("ms"))
                "unload" -> unload(args.optInt("gen", gen))
                "volume" -> setVolume(args.optDouble("volume", 1.0).toFloat())
                "rate" -> setRate(args.optInt("gen", gen), args.optDouble("rate", 1.0).toFloat())
                "meta" -> setMeta(args)
                "release" -> release()
                else -> {
                    reply.failure(PluginFailure("NoMethod", method))
                    return
                }
            }
            reply.success(null)
        } catch (t: Throwable) {
            log("$method: $t")
            reply.failure(PluginFailure("Exception", t.toString()))
        }
    }

    // ---- the player, the session and the service

    private fun ensurePlayer(): ExoPlayer {
        player?.let { return it }
        val ctx: Context = PluginHost.context
        val p = ExoPlayer.Builder(ctx).build()
        p.setAudioAttributes(
            AudioAttributes.Builder()
                .setUsage(C.USAGE_MEDIA)
                .setContentType(C.AUDIO_CONTENT_TYPE_MUSIC)
                .build(),
            true,
        )
        p.volume = volume
        p.setPlaybackSpeed(rate)
        p.addListener(playerListener)
        val f = Forwarder(p)
        val b = MediaSession.Builder(ctx, f)
        runCatching {
            ctx.packageManager.getLaunchIntentForPackage(ctx.packageName)?.let { i ->
                b.setSessionActivity(
                    PendingIntent.getActivity(ctx, 0, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
                )
            }
        }
        val s = b.build()
        activeSession = s
        forwarder = f
        session = s
        player = p
        askNotificationPermission(ctx)
        // The notification and the foreground service that keeps playing
        // with the screen off: the service adds the session on its start.
        runCatching { ctx.startService(Intent(ctx, VinylMediaService::class.java)) }
            .onFailure { log("start service: $it") }
        val t = object : Runnable {
            override fun run() {
                val cur = player
                val g = gen
                if (cur != null && g != 0 && cur.isPlaying) emit(g, "time", cur.currentPosition / 1000.0)
                main.postDelayed(this, 500)
            }
        }
        tick = t
        main.postDelayed(t, 500)
        return p
    }

    private fun askNotificationPermission(ctx: Context) {
        if (askedNotification || android.os.Build.VERSION.SDK_INT < 33) return
        askedNotification = true
        if (ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) return
        runCatching {
            PluginHost.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS)) { }
        }.onFailure { log("notification permission: $it") }
    }

    private val playerListener = object : Player.Listener {
        override fun onPlaybackStateChanged(state: Int) {
            val p = player ?: return
            val g = gen
            if (g == 0) return
            when (state) {
                Player.STATE_BUFFERING -> emit(g, "waiting", p.currentPosition / 1000.0)
                Player.STATE_READY -> {
                    val d = p.duration
                    if (d != C.TIME_UNSET && d > 0) emit(g, "duration", d / 1000.0)
                    log("gen=$g ready duration=$d")
                }
                Player.STATE_ENDED -> {
                    val d = p.duration
                    val secs = if (d != C.TIME_UNSET && d > 0) d / 1000.0 else p.currentPosition / 1000.0
                    log("gen=$g ended at $secs")
                    emit(g, "ended", secs, "native", ++endSeq)
                }
                else -> {}
            }
        }

        override fun onIsPlayingChanged(isPlaying: Boolean) {
            val p = player ?: return
            val g = gen
            if (g == 0) return
            emit(g, if (isPlaying) "playing" else "pause", p.currentPosition / 1000.0)
        }

        override fun onPlayerError(error: PlaybackException) {
            val p = player ?: return
            val g = gen
            if (g == 0) return
            val msg = describe(error)
            log("gen=$g error: $msg")
            emit(g, "error", p.currentPosition / 1000.0, msg)
        }
    }

    /** The player the MediaSession drives: what the systems asks (the
     * notification's buttons, the lock screen, the headset) goes to Go, which
     * owns what plays and when; the app's own calls reach the ExoPlayer
     * under it and never come here. */
    private inner class Forwarder(delegate: Player) : ForwardingPlayer(delegate) {
        override fun addListener(listener: Player.Listener) {
            super.addListener(listener)
            forwardListeners.add(listener)
        }

        override fun removeListener(listener: Player.Listener) {
            super.removeListener(listener)
            forwardListeners.remove(listener)
        }

        override fun getMediaMetadata(): MediaMetadata = metadata

        override fun play() = command("play")
        override fun pause() = command("pause")
        override fun setPlayWhenReady(playWhenReady: Boolean) = command(if (playWhenReady) "play" else "pause")

        override fun seekTo(positionMs: Long) {
            player?.seekTo(positionMs)
            emit(gen, "seeked", positionMs / 1000.0)
        }

        override fun seekTo(mediaItemIndex: Int, positionMs: Long) {
            if (mediaItemIndex == 0) seekTo(positionMs)
        }

        override fun seekToDefaultPosition() = seekTo(0L)

        override fun seekToDefaultPosition(mediaItemIndex: Int) {
            if (mediaItemIndex == 0) seekTo(0L)
        }

        override fun seekToNext() = command("next")
        override fun seekToNextMediaItem() = command("next")
        override fun seekToPrevious() = command("prev")
        override fun seekToPreviousMediaItem() = command("prev")
        override fun hasNextMediaItem(): Boolean = true
        override fun hasPreviousMediaItem(): Boolean = true

        override fun getAvailableCommands(): Player.Commands =
            super.getAvailableCommands().buildUpon()
                .add(Player.COMMAND_SEEK_TO_NEXT)
                .add(Player.COMMAND_SEEK_TO_NEXT_MEDIA_ITEM)
                .add(Player.COMMAND_SEEK_TO_PREVIOUS)
                .add(Player.COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM)
                .build()

        private fun command(cmd: String) {
            PluginHost.emit(PLUGIN, "command", JSONObject().put("cmd", cmd).put("posMs", 0))
        }
    }

    // ---- tracks

    private fun load(a: JSONObject) {
        val g = a.optInt("gen")
        val url = a.optString("url")
        val hls = a.optBoolean("hls", true)
        val licenseUrl = a.optString("licenseUrl")
        val certUrl = a.optString("certUrl")
        log("load gen=$g hls=$hls url=$url")
        val p = ensurePlayer()
        // The old item stays in the session until the new source replaces
        // it: no blank gap between two tracks in the media panel.
        sourceReady = false
        gen = g
        wantPlay = false
        pendingSeekMs = -1L
        // The track's metadata arrives with the load: the media item is made
        // with it, so the session has the title from the first moment.
        if (a.optBoolean("hasMeta", false)) {
            metadata = metadataOf(a)
            // Tell the session at once, before the new source is ready: the
            // media panel swaps from one track to the next without going
            // blank between them.
            for (l in ArrayList(forwardListeners)) runCatching { l.onMediaMetadataChanged(metadata) }
        }
        val e = ++epoch
        // The Widevine provisioning certificate comes off the network: off
        // the main thread, and the source is built when it is back.
        Thread {
            val cert = if (licenseUrl.isNotEmpty() && certUrl.isNotEmpty()) fetch(certUrl) else null
            main.post {
                if (e != epoch) return@post
                try {
                    setSource(p, url, hls, licenseUrl, cert)
                } catch (t: Throwable) {
                    log("build gen=$g: $t")
                    emit(g, "error", 0.0, "playbackError build: $t")
                }
            }
        }.start()
    }

    private fun setSource(p: ExoPlayer, url: String, hls: Boolean, licenseUrl: String, cert: ByteArray?) {
        val ctx: Context = PluginHost.context
        val http = DefaultHttpDataSource.Factory()
            .setUserAgent("VinylAndroid/1.0")
            .setAllowCrossProtocolRedirects(true)
            .setConnectTimeoutMs(15000)
            .setReadTimeoutMs(30000)
        val ds = DefaultDataSource.Factory(ctx, http)
        val item = MediaItem.Builder().setUri(url).setMediaMetadata(metadata).build()
        val source: MediaSource = when {
            hls && licenseUrl.isNotEmpty() -> {
                val provider = ExoMediaDrm.Provider { uuid ->
                    val drm = FrameworkMediaDrm.newInstance(uuid)
                    if (cert != null) {
                        try {
                            // As EME's serverCertificate: the licence binds to this device alone.
                            drm.setPropertyByteArray("serviceCertificate", cert)
                            log("serviceCertificate set (${cert.size} bytes)")
                        } catch (t: Throwable) {
                            log("serviceCertificate: $t")
                        }
                    }
                    drm
                }
                val drm = DefaultDrmSessionManager.Builder()
                    .setUuidAndExoMediaDrmProvider(C.WIDEVINE_UUID, provider)
                    .setMultiSession(false)
                    .build(HttpMediaDrmCallback(licenseUrl, ds))
                HlsMediaSource.Factory(ds)
                    .setAllowChunklessPreparation(false)
                    .setDrmSessionManagerProvider(DrmSessionManagerProvider { drm })
                    .createMediaSource(item)
            }
            hls -> HlsMediaSource.Factory(ds)
                .setAllowChunklessPreparation(false)
                .createMediaSource(item)
            else -> ProgressiveMediaSource.Factory(ds).createMediaSource(item)
        }
        p.setMediaSource(source)
        p.prepare()
        sourceReady = true
        if (pendingSeekMs >= 0) {
            p.seekTo(pendingSeekMs)
            pendingSeekMs = -1L
        }
        if (wantPlay) p.play()
    }

    private fun play(g: Int) {
        if (gen == 0 || g != gen) return
        wantPlay = true
        if (sourceReady) player?.play()
    }

    private fun pause(g: Int) {
        if (gen == 0 || g != gen) return
        wantPlay = false
        player?.pause()
    }

    private fun seek(g: Int, ms: Long) {
        if (gen == 0 || g != gen) return
        val p = player
        if (p != null && sourceReady) {
            p.seekTo(ms)
            emit(gen, "seeked", ms / 1000.0)
        } else {
            pendingSeekMs = ms
        }
    }

    private fun unload(g: Int) {
        if (g != 0 && g != gen) return
        stopAndKeep()
    }

    /** Stops the track but keeps it in the session: the next track is on its
     * way, and the system's media panel keeps showing what played, or the new
     * title once Go tells it, rather than going blank in between. */
    private fun stopAndKeep() {
        epoch++
        val p = player
        if (p != null) runCatching { p.pause() }
        sourceReady = false
        gen = 0
        wantPlay = false
        pendingSeekMs = -1L
    }

    private fun release() {
        stopAndKeep()
        player?.let { runCatching { it.clearMediaItems() } }
        metadata = MediaMetadata.EMPTY
        for (l in ArrayList(forwardListeners)) runCatching { l.onMediaMetadataChanged(metadata) }
    }


    private fun setVolume(v: Float) {
        volume = v.coerceIn(0f, 1f)
        player?.volume = volume
    }

    private fun setRate(g: Int, r: Float) {
        if (r <= 0f) return
        rate = r
        if (gen == 0 || g == gen) player?.setPlaybackSpeed(r)
    }

    // ---- metadata

    private fun setMeta(a: JSONObject) {
        if (a.optBoolean("clear", false)) {
            metadata = MediaMetadata.EMPTY
        } else {
            metadata = metadataOf(a)
        }
        val md = metadata
        // Tell what listens on the forwarding player — the session — that
        // the track's metadata changed, as a MediaItem's would have.
        for (l in ArrayList(forwardListeners)) {
            runCatching { l.onMediaMetadataChanged(md) }
        }
        log("meta: title=${md.title} artist=${md.artist} artwork=${md.artworkData?.size ?: 0}")
    }

    private fun metadataOf(a: JSONObject): MediaMetadata {
        val b = MediaMetadata.Builder()
            .setTitle(a.optString("title", ""))
            .setArtist(a.optString("artist", ""))
            .setAlbumTitle(a.optString("album", ""))
        val ms = a.optLong("durationMs", 0L)
        if (ms > 0) b.setDurationMs(ms)
        val art = a.optString("artwork", "")
        if (art.isNotEmpty()) {
            runCatching {
                val bytes = Base64.decode(art, Base64.DEFAULT)
                b.setArtworkData(bytes, MediaMetadata.PICTURE_TYPE_FRONT_COVER)
            }
        }
        return b.build()
    }

    // ---- helpers

    private fun fetch(url: String): ByteArray? {
        try {
            val c = URL(url).openConnection() as HttpURLConnection
            c.connectTimeout = 8000
            c.readTimeout = 8000
            c.requestMethod = "GET"
            val code = c.responseCode
            if (code != 200) {
                log("cert http=$code")
                c.disconnect()
                return null
            }
            return c.inputStream.use { it.readBytes() }
        } catch (t: Throwable) {
            log("cert: $t")
            return null
        }
    }

    private fun describe(e: PlaybackException): String {
        val sb = StringBuilder("playbackError ")
        sb.append(codeName(e.errorCode))
        var c: Throwable? = e
        var n = 0
        while (c != null && n < 5) {
            if (n > 0) sb.append(" <- ").append(c.javaClass.simpleName)
            val m = c.message
            if (!m.isNullOrEmpty()) sb.append(": ").append(m.take(200))
            c = c.cause
            n++
        }
        return sb.toString()
    }

    private fun codeName(code: Int): String = when (code) {
        PlaybackException.ERROR_CODE_DRM_SCHEME_UNSUPPORTED -> "DRM_SCHEME_UNSUPPORTED"
        PlaybackException.ERROR_CODE_DRM_PROVISIONING_FAILED -> "DRM_PROVISIONING_FAILED"
        PlaybackException.ERROR_CODE_DRM_CONTENT_ERROR -> "DRM_CONTENT_ERROR"
        PlaybackException.ERROR_CODE_DRM_LICENSE_ACQUISITION_FAILED -> "DRM_LICENSE_ACQUISITION_FAILED"
        PlaybackException.ERROR_CODE_DRM_DISALLOWED_OPERATION -> "DRM_DISALLOWED_OPERATION"
        PlaybackException.ERROR_CODE_DRM_SYSTEM_ERROR -> "DRM_SYSTEM_ERROR"
        PlaybackException.ERROR_CODE_DRM_LICENSE_EXPIRED -> "DRM_LICENSE_EXPIRED"
        PlaybackException.ERROR_CODE_DRM_DEVICE_REVOKED -> "DRM_DEVICE_REVOKED"
        PlaybackException.ERROR_CODE_DRM_UNSPECIFIED -> "DRM_UNSPECIFIED"
        PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_FAILED -> "IO_NETWORK_CONNECTION_FAILED"
        PlaybackException.ERROR_CODE_IO_NETWORK_CONNECTION_TIMEOUT -> "IO_NETWORK_CONNECTION_TIMEOUT"
        PlaybackException.ERROR_CODE_IO_BAD_HTTP_STATUS -> "IO_BAD_HTTP_STATUS"
        PlaybackException.ERROR_CODE_IO_INVALID_HTTP_CONTENT_TYPE -> "IO_INVALID_HTTP_CONTENT_TYPE"
        PlaybackException.ERROR_CODE_IO_CLEARTEXT_NOT_PERMITTED -> "IO_CLEARTEXT_NOT_PERMITTED"
        PlaybackException.ERROR_CODE_IO_FILE_NOT_FOUND -> "IO_FILE_NOT_FOUND"
        PlaybackException.ERROR_CODE_DECODER_INIT_FAILED -> "DECODER_INIT_FAILED"
        PlaybackException.ERROR_CODE_DECODING_FAILED -> "DECODING_FAILED"
        PlaybackException.ERROR_CODE_AUDIO_TRACK_INIT_FAILED -> "AUDIO_TRACK_INIT_FAILED"
        PlaybackException.ERROR_CODE_PARSING_MANIFEST_MALFORMED -> "PARSING_MANIFEST_MALFORMED"
        PlaybackException.ERROR_CODE_PARSING_CONTAINER_MALFORMED -> "PARSING_CONTAINER_MALFORMED"
        PlaybackException.ERROR_CODE_PARSING_CONTAINER_UNSUPPORTED -> "PARSING_CONTAINER_UNSUPPORTED"
        else -> code.toString()
    }

    companion object {
        private const val TAG = "VinylPlayer"
        private const val PLUGIN = "vinylplayer"

        /** The session the media service adds, once it is there. */
        @Volatile
        var activeSession: MediaSession? = null
    }
}

/**
 * The service that keeps what plays in the system's media panel: the
 * notification, the lock screen and the foreground playback. It is the
 * [MediaSessionService] media3's notification and lock screen controls hang
 * off; the session itself is the player plugin's.
 */
@OptIn(UnstableApi::class)
class VinylMediaService : MediaSessionService() {
    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val s = VinylPlayerPlugin.activeSession
        if (s != null && !isSessionAdded(s)) {
            runCatching { addSession(s) }.onFailure { Log.i("VinylPlayer", "addSession: $it") }
        }
        return super.onStartCommand(intent, flags, startId)
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaSession? =
        VinylPlayerPlugin.activeSession

    override fun onDestroy() {
        val s = VinylPlayerPlugin.activeSession
        if (s != null && isSessionAdded(s)) runCatching { removeSession(s) }
        super.onDestroy()
    }
}
