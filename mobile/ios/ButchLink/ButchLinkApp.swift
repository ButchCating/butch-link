import SwiftUI
import WebKit
import NetworkExtension
import ButchCore

private let appGroupID = "group.com.butchcating.butchlink"

func sharedDataDir() -> String {
    if let url = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroupID) {
        return url.path
    }
    return FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first!.path
}

final class TunnelBridge: NSObject, ObservableObject, MobilecoreTunnelCallbackProtocol {
    @Published var uiURL: URL?
    @Published var errorMessage: String?

    func boot() {
        let dir = sharedDataDir()
        let result = MobilecoreStart(dir, self)
        if result.hasPrefix("ERR:") {
            DispatchQueue.main.async {
                self.errorMessage = String(result.dropFirst(4))
            }
            return
        }
        DispatchQueue.main.async {
            self.uiURL = URL(string: result)
        }
    }

    func onTunnelStateChanged(_ state: String?, httpPort: Int, socksPort: Int) {
        guard let st = state else { return }
        DispatchQueue.main.async {
            if st == "connected" {
                self.startSystemVPN(httpPort: httpPort)
            } else if st == "disconnected" {
                self.stopSystemVPN()
            }
        }
    }

    private func startSystemVPN(httpPort: Int) {
        NETunnelProviderManager.loadAllFromPreferences { managers, _ in
            let manager = managers?.first ?? NETunnelProviderManager()
            let proto = NETunnelProviderProtocol()
            proto.providerBundleIdentifier = "com.butchcating.butchlink.PacketTunnel"
            proto.serverAddress = "Butch Link SSH Router"
            proto.providerConfiguration = ["httpPort": httpPort]

            manager.protocolConfiguration = proto
            manager.localizedDescription = "Butch Link"
            manager.isEnabled = true

            manager.saveToPreferences { err in
                if err != nil { return }
                manager.loadFromPreferences { err2 in
                    if err2 != nil { return }
                    try? manager.connection.startVPNTunnel()
                }
            }
        }
    }

    private func stopSystemVPN() {
        NETunnelProviderManager.loadAllFromPreferences { managers, _ in
            managers?.forEach { $0.connection.stopVPNTunnel() }
        }
    }
}

struct LocalWebView: UIViewRepresentable {
    let url: URL

    func makeUIView(context: Context) -> WKWebView {
        let cfg = WKWebViewConfiguration()
        cfg.allowsInlineMediaPlayback = true
        let webView = WKWebView(frame: .zero, configuration: cfg)
        webView.scrollView.bounces = false
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.load(URLRequest(url: url))
        return webView
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}
}

@main
struct ButchLinkApp: App {
    @StateObject private var bridge = TunnelBridge()

    var body: some Scene {
        WindowGroup {
            Group {
                if let url = bridge.uiURL {
                    LocalWebView(url: url)
                        .ignoresSafeArea()
                } else if let err = bridge.errorMessage {
                    VStack(spacing: 12) {
                        Text("启动核心引擎失败").font(.headline)
                        Text(err).font(.footnote).foregroundColor(.secondary)
                    }.padding()
                } else {
                    ProgressView("正在启动 Butch Link...")
                }
            }
            .onAppear {
                bridge.boot()
            }
        }
    }
}
