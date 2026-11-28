import NetworkExtension
import ButchCore

private let appGroupID = "group.com.butchcating.butchlink"

class PacketTunnelProvider: NEPacketTunnelProvider {

    override func startTunnel(options: [String : NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        let dataDir = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroupID)?.path
            ?? FileManager.default.urls(for: .documentDirectory, in: .userDomainMask).first!.path

        let res = MobilecoreStartProxyOnly(dataDir)
        if res.hasPrefix("ERR:") {
            let msg = String(res.dropFirst(4))
            completionHandler(NSError(domain: "com.butchcating.butchlink", code: 1, userInfo: [NSLocalizedDescriptionKey: msg]))
            return
        }

        let httpPort = MobilecoreGetHTTPPort()
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        settings.mtu = 1500

        let ipv4 = NEIPv4Settings(addresses: ["10.88.0.2"], subnetMasks: ["255.255.255.0"])
        ipv4.includedRoutes = [NEIPv4Route(destinationAddress: "10.88.0.0", subnetMask: "255.255.255.0")]
        settings.ipv4Settings = ipv4

        let proxy = NEProxySettings()
        proxy.httpEnabled = true
        proxy.httpServer = NEProxyServer(address: "127.0.0.1", port: httpPort)
        proxy.httpsEnabled = true
        proxy.httpsServer = NEProxyServer(address: "127.0.0.1", port: httpPort)
        proxy.matchDomains = [""]
        settings.proxySettings = proxy

        setTunnelNetworkSettings(settings) { err in
            completionHandler(err)
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        MobilecoreStop()
        completionHandler()
    }
}
