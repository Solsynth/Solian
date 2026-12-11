import Cocoa
import FlutterMacOS
import multiview_desktop

@main
class AppDelegate: FlutterAppDelegate {
  private let deepLinkChannelName = "dev.solsynth.solian/deeplink"
  private var deepLinkChannel: FlutterMethodChannel?
  private var pendingDeepLinkURL: String?

  override func applicationWillFinishLaunching(_ notification: Notification) {
    super.applicationWillFinishLaunching(notification)
    // `applicationDidFinishLaunching` is not reliably delivered to the
    // Flutter macOS embedder delegate, so re-apply the persisted icon choice
    // here instead (runs before the Dock shows the app).
    AppIconChannel.applyPersistedIconIfNeeded()
  }

  func setupDeepLinkChannel(binaryMessenger: FlutterBinaryMessenger) {
    let channel = FlutterMethodChannel(
      name: deepLinkChannelName,
      binaryMessenger: binaryMessenger
    )
    channel.setMethodCallHandler { [weak self] call, result in
      switch call.method {
      case "consumePendingDeepLink":
        result(self?.consumePendingDeepLink())
      default:
        result(FlutterMethodNotImplemented)
      }
    }
    deepLinkChannel = channel
    emitPendingDeepLinkIfNeeded()
  }

  func setupAppIconChannel(binaryMessenger: FlutterBinaryMessenger) {
    AppIconChannel.install(binaryMessenger: binaryMessenger)
  }

  override func application(
    _ application: NSApplication,
    continue userActivity: NSUserActivity,
    restorationHandler: @escaping ([NSUserActivityRestoring]) -> Void
  ) -> Bool {
    guard let webpageURL = userActivity.webpageURL else {
      return super.application(
        application,
        continue: userActivity,
        restorationHandler: restorationHandler
      )
    }
    return handleIncomingDeepLink(webpageURL)
  }

  private func handleIncomingDeepLink(_ url: URL) -> Bool {
    let isSolianLink = url.scheme == "solian"
    let isSolianWebLink =
      (url.scheme == "http" || url.scheme == "https") &&
      url.host == "solian.app"
    guard isSolianLink || isSolianWebLink else {
      return false
    }
    pendingDeepLinkURL = url.absoluteString
    emitPendingDeepLinkIfNeeded()
    return true
  }

  private func emitPendingDeepLinkIfNeeded() {
    guard let urlString = pendingDeepLinkURL, let channel = deepLinkChannel else {
      return
    }
    channel.invokeMethod("onDeepLink", arguments: urlString)
  }

  private func consumePendingDeepLink() -> String? {
    defer { pendingDeepLinkURL = nil }
    return pendingDeepLinkURL
  }

  override func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
    return MultiviewDesktopPlugin.applicationShouldTerminateAfterLastWindowClosed()
  }

  override func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool {
    return true
  }

  override func applicationShouldTerminate(_ sender: NSApplication)
    -> NSApplication.TerminateReply
  {
    return MultiviewDesktopPlugin.applicationShouldTerminate(sender)
  }

  override func applicationDockMenu(_ sender: NSApplication) -> NSMenu? {
    return MultiviewDesktopPlugin.applicationDockMenu(sender)
  }

  override func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool)
    -> Bool
  {
    if MultiviewDesktopPlugin.applicationShouldHandleReopen(
      sender,
      hasVisibleWindows: flag
    ) {
      return true
    }
    return super.applicationShouldHandleReopen(sender, hasVisibleWindows: flag)
  }
}
