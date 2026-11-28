package com.butchcating.butchlink

import android.annotation.SuppressLint
import android.app.Activity
import android.content.Intent
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import mobilecore.Mobilecore
import mobilecore.TunnelCallback

class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private var fileChooserCallback: ValueCallback<Array<Uri>>? = null
    private var pendingHttpPort: Int = 10809
    private var pendingSocksPort: Int = 10808

    private val vpnPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) { result ->
        if (result.resultCode == Activity.RESULT_OK) {
            startButchVpn(pendingHttpPort, pendingSocksPort)
        } else {
            Toast.makeText(this, "需要授予 VPN 权限以启用全局/规则分流", Toast.LENGTH_SHORT).show()
        }
    }

    private val filePickerLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) { result ->
        val uris = if (result.resultCode == Activity.RESULT_OK && result.data != null) {
            WebChromeClient.FileChooserParams.parseResult(result.resultCode, result.data)
        } else {
            null
        }
        fileChooserCallback?.onReceiveValue(uris)
        fileChooserCallback = null
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        webView = WebView(this)
        setContentView(webView)

        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            allowFileAccess = false
            databaseEnabled = true
        }

        webView.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                val url = request?.url?.toString() ?: return false
                if (url.startsWith("http://127.0.0.1:18088") || url.startsWith("http://localhost:18088")) {
                    return false
                }
                startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
                return true
            }
        }

        webView.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(
                webView: WebView?,
                filePathCallback: ValueCallback<Array<Uri>>?,
                fileChooserParams: FileChooserParams?
            ): Boolean {
                fileChooserCallback?.onReceiveValue(null)
                fileChooserCallback = filePathCallback
                return try {
                    val intent = fileChooserParams?.createIntent() ?: Intent(Intent.ACTION_GET_CONTENT).apply {
                        type = "*/*"
                        addCategory(Intent.CATEGORY_OPENABLE)
                    }
                    filePickerLauncher.launch(intent)
                    true
                } catch (e: Exception) {
                    fileChooserCallback = null
                    false
                }
            }
        }

        val callback = object : TunnelCallback {
            override fun onTunnelStateChanged(state: String?, httpPort: Long, socksPort: Long) {
                runOnUiThread {
                    when (state) {
                        "connected" -> ensureVpnStarted(httpPort.toInt(), socksPort.toInt())
                        "disconnected" -> stopButchVpn()
                    }
                }
            }
        }

        val uiUrl = Mobilecore.start(filesDir.absolutePath, callback)
        if (uiUrl.startsWith("ERR:")) {
            Toast.makeText(this, "启动核心引擎失败: ${uiUrl.removePrefix("ERR:")}", Toast.LENGTH_LONG).show()
        } else {
            webView.loadUrl(uiUrl)
        }
    }

    private fun ensureVpnStarted(httpPort: Int, socksPort: Int) {
        pendingHttpPort = httpPort
        pendingSocksPort = socksPort
        val prepareIntent = VpnService.prepare(this)
        if (prepareIntent != null) {
            vpnPermissionLauncher.launch(prepareIntent)
        } else {
            startButchVpn(httpPort, socksPort)
        }
    }

    private fun startButchVpn(httpPort: Int, socksPort: Int) {
        val intent = Intent(this, ButchVpnService::class.java).apply {
            action = ButchVpnService.ACTION_START
            putExtra(ButchVpnService.EXTRA_HTTP_PORT, httpPort)
            putExtra(ButchVpnService.EXTRA_SOCKS_PORT, socksPort)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            startForegroundService(intent)
        } else {
            startService(intent)
        }
    }

    private fun stopButchVpn() {
        val intent = Intent(this, ButchVpnService::class.java).apply {
            action = ButchVpnService.ACTION_STOP
        }
        startService(intent)
    }

    override fun onDestroy() {
        super.onDestroy()
        if (isFinishing) {
            stopButchVpn()
            Mobilecore.stop()
        }
    }
}
