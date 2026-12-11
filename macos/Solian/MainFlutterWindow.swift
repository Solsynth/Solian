import Cocoa
import FlutterMacOS
import multiview_desktop

class MainFlutterWindow: NSWindow {
  override func awakeFromNib() {
    let engine = FlutterEngine(
      name: "main_flutter_engine",
      project: nil,
      allowHeadlessExecution: true
    )
    MultiviewDesktopPlugin.prepareEngine(engine, window: self)

    let flutterViewController = FlutterViewController(
      engine: engine,
      nibName: nil,
      bundle: nil
    )
    flutterViewController.backgroundColor = .clear
    // Force the controller's view to load before registrars are created so
    // plugins that resolve their hosting view can find it.
    flutterViewController.loadView()
    let windowFrame = self.frame
    self.contentViewController = flutterViewController
    self.setFrame(windowFrame, display: false)

    super.awakeFromNib()

    // Register after the controller's view is attached to the window: some
    // plugins resolve their NSWindow from the registrar's view, which is nil
    // while `awakeFromNib` is still loading.
    RegisterGeneratedPlugins(registry: flutterViewController)
    if let appDelegate = NSApp.delegate as? AppDelegate {
      appDelegate.setupDeepLinkChannel(
        binaryMessenger: flutterViewController.engine.binaryMessenger
      )
      appDelegate.setupAppIconChannel(
        binaryMessenger: flutterViewController.engine.binaryMessenger
      )
    }
  }
}
