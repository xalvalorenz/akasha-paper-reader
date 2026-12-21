import Cocoa
import WebKit
import Darwin

// This local Swift build has no account, login, or chat automation code.
// ChatGPT opens only on an explicit command, without receiving any payload.
@MainActor
final class AkashaWindow: NSObject, NSApplicationDelegate, NSWindowDelegate,
                          WKUIDelegate, WKNavigationDelegate, WKScriptMessageHandler {
    private var service: LoopbackServer?
    private var window: NSWindow?
    private var web: WKWebView?
    private var ready = false
    private var closing = false

    private func alert(_ title: String, _ text: String) {
        let dialog = NSAlert()
        dialog.messageText = title
        dialog.informativeText = text
        dialog.runModal()
    }

    private func menus() {
        let bar = NSMenu()
        func submenu(_ name: String) -> NSMenu {
            let item = bar.addItem(withTitle: name, action: nil, keyEquivalent: "")
            let menu = NSMenu(title: name)
            item.submenu = menu
            return menu
        }
        let program = submenu("虚空终端")
        program.addItem(withTitle:"隐藏虚空终端", action:#selector(NSApplication.hide(_:)), keyEquivalent:"h")
        program.addItem(.separator())
        program.addItem(withTitle:"退出虚空终端", action:#selector(NSApplication.terminate(_:)), keyEquivalent:"q")
        let edit = submenu("编辑")
        for (name, action, key) in [("撤销","undo:","z"), ("重做","redo:","Z"),
                                     ("剪切","cut:","x"), ("复制","copy:","c"),
                                     ("粘贴","paste:","v"), ("全选","selectAll:","a")] {
            edit.addItem(withTitle:name, action: NSSelectorFromString(action), keyEquivalent:key)
        }
        let win = submenu("窗口")
        win.addItem(withTitle:"最小化", action:#selector(NSWindow.performMiniaturize(_:)), keyEquivalent:"m")
        win.addItem(withTitle:"缩放", action:#selector(NSWindow.performZoom(_:)), keyEquivalent:"")
        win.addItem(withTitle:"关闭", action:#selector(NSWindow.performClose(_:)), keyEquivalent:"w")
        NSApp.mainMenu = bar
        NSApp.windowsMenu = win
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        menus()
        NSApp.activate(ignoringOtherApps: true)
        do {
            guard let resources = Bundle.main.resourceURL else { throw ReaderIssue("找不到应用资源目录。") }
            let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                       appropriateFor: nil, create: true)
            let root = support.appendingPathComponent("Akasha", isDirectory: true)
            let server = try LoopbackServer(root: root, resources: resources)
            service = server
            server.start()

            let panel = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1280, height: 800),
                                 styleMask: [.titled, .closable, .miniaturizable, .resizable],
                                 backing: .buffered, defer: false)
            panel.title = "虚空终端"
            panel.minSize = NSSize(width: 920, height: 610)
            panel.isReleasedWhenClosed = false
            panel.delegate = self
            panel.center()
            panel.setFrameAutosaveName("AkashaSwiftReader")
            let config = WKWebViewConfiguration()
            config.websiteDataStore = .nonPersistent()
            config.userContentController.add(self, name: "akasha")
            let page = WKWebView(frame: panel.contentView?.bounds ?? .zero, configuration: config)
            page.autoresizingMask = [.width, .height]
            page.navigationDelegate = self
            page.uiDelegate = self
            panel.contentView = page
            window = panel
            web = page
            panel.makeKeyAndOrderFront(nil)
            panel.makeFirstResponder(page)
            page.load(URLRequest(url: server.entry))
        } catch {
            alert("打开论文库失败", error.localizedDescription)
            NSApp.terminate(nil)
        }
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        NSApp.terminate(nil)
        return false
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        guard ready, let page = web else { return .terminateNow }
        if closing { return .terminateLater }
        closing = true
        let flush = """
            if (typeof window.akashaBeforeClose !== 'function') return true;
            return await Promise.race([window.akashaBeforeClose(), new Promise(r => setTimeout(() => r(false), 8000))]);
            """
        page.callAsyncJavaScript(flush, arguments: [:], in: nil, in: .page) { [weak self] result in
            let saved = (try? result.get() as? Bool) == true
            var quit = saved
            if !saved {
                let panel = NSAlert()
                panel.messageText = "尚未确认笔记已保存"
                panel.informativeText = "现在退出可能丢失最后一次编辑。建议返回并重试保存。"
                panel.addButton(withTitle:"返回")
                panel.addButton(withTitle:"仍然退出")
                quit = panel.runModal() == .alertSecondButtonReturn
            }
            self?.closing = false
            NSApp.reply(toApplicationShouldTerminate: quit)
        }
        return .terminateLater
    }

    private func isLocal(_ url: URL?) -> Bool {
        guard let origin = service?.origin, let target = url?.absoluteString else { return false }
        return target == origin + "/" || target.hasPrefix(origin + "/#")
    }

    private func exportName(_ name: String) -> Bool {
        let file = name as NSString
        let invalid = name.unicodeScalars.contains { v in
            CharacterSet.controlCharacters.contains(v) || (0x202a...0x202e).contains(v.value)
                || (0x2066...0x2069).contains(v.value)
        }
        let extensions = ["md", "tex", "txt", "pdf", "html", "json", "svg", "zip", "csv", "tsv"]
        return name == file.lastPathComponent && !invalid && !name.hasPrefix(".")
            && !name.contains(":") && !name.contains("\\") && extensions.contains(file.pathExtension.lowercased())
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        let allowed = webView === web && navigationAction.targetFrame?.isMainFrame == true
            && isLocal(navigationAction.request.url)
        decisionHandler(allowed ? .allow : .cancel)
    }
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) { ready = true }
    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!,
                 withError error: Error) {
        let e = error as NSError
        if e.code == NSURLErrorCancelled || (e.domain == "WebKitErrorDomain" && e.code == 102) { return }
        ready = false
        alert("本机阅读窗口无法加载", "请退出并重新打开应用。")
    }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        ready = false
        alert("阅读窗口已停止", "即将重新载入本机论文库。尚未保存的输入可能丢失。")
        if let url = service?.entry { webView.load(URLRequest(url: url)) }
    }

    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        guard webView === web, frame.isMainFrame, isLocal(webView.url) else { completionHandler(nil); return }
        let dialog = NSOpenPanel()
        dialog.canChooseFiles = true
        dialog.canChooseDirectories = false
        dialog.allowsMultipleSelection = parameters.allowsMultipleSelection
        completionHandler(dialog.runModal() == .OK ? dialog.urls : nil)
    }

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.webView === web, message.frameInfo.isMainFrame, isLocal(message.webView?.url), message.name == "akasha",
              let fields = message.body as? [String: Any], let command = fields["command"] as? String else { return }
        switch command {
        case "quit": NSApp.terminate(nil)
        case "chatgpt": openChatGPT()
        case "save":
            guard let name = fields["name"] as? String, exportName(name), let encoded = fields["data"] as? String,
                  let bytes = Data(base64Encoded: encoded) else {
                alert("无法保存", "导出的文件不完整，请重试。")
                return
            }
            let panel = NSSavePanel()
            panel.canCreateDirectories = true
            panel.nameFieldStringValue = (name as NSString).lastPathComponent
            guard panel.runModal() == .OK, let url = panel.url else { return }
            guard url.isFileURL, exportName(url.lastPathComponent),
                  url.pathExtension.lowercased() == (name as NSString).pathExtension.lowercased() else {
                alert("文件未保存", "请使用普通文件名并保留原扩展名。")
                return
            }
            do { try bytes.write(to: url, options: .atomic) }
            catch { alert("保存失败", error.localizedDescription) }
        default: break
        }
    }

    private func openChatGPT() {
        let workspace = NSWorkspace.shared
        let names = ["ChatGPT.app", "ChatGPT Classic.app"]
        let bundleIDs = ["com.openai.codex", "com.openai.chat"]
        let search = [URL(fileURLWithPath: "/Applications", isDirectory: true),
                       FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent("Applications")]
        var candidates = names.flatMap { name in search.map { $0.appendingPathComponent(name) } }
        candidates += bundleIDs.compactMap { workspace.urlForApplication(withBundleIdentifier: $0) }
        for item in candidates {
            let url = item.resolvingSymlinksInPath()
            guard search.contains(where: { url.path.hasPrefix($0.path + "/") }),
                  names.contains(url.lastPathComponent), let bundle = Bundle(url: url),
                  let id = bundle.bundleIdentifier, bundleIDs.contains(id) else { continue }
            let name = (bundle.object(forInfoDictionaryKey: "CFBundleDisplayName") as? String)
                    ?? (bundle.object(forInfoDictionaryKey: "CFBundleName") as? String)
                    ?? url.deletingPathExtension().lastPathComponent
            guard name == "ChatGPT" || name == "ChatGPT Classic" else { continue }
            workspace.openApplication(at: url, configuration: NSWorkspace.OpenConfiguration()) { _, error in
                if let problem = error {
                    DispatchQueue.main.async {
                        let dialog = NSAlert()
                        dialog.messageText = "未能打开 ChatGPT"
                        dialog.informativeText = problem.localizedDescription
                        dialog.runModal()
                    }
                }
            }
            return
        }
        alert("未找到可打开的 ChatGPT", "请在访达中手动打开已安装的 ChatGPT，把阅读指令和论文放进对话，再确认发送。")
    }
}

// New library files and temporary exports default to owner access.
_ = Darwin.umask(0o077)
if CommandLine.arguments.contains("--self-test") {
    do {
        guard let resources = Bundle.main.resourceURL else { throw ReaderIssue("找不到自测资源。") }
        try PaperStore.selfTest(samples: resources.appendingPathComponent("sample", isDirectory: true))
        print("临时论文库自测通过。")
        exit(EXIT_SUCCESS)
    } catch {
        FileHandle.standardError.write(Data(("临时论文库自测失败，" + error.localizedDescription + "\n").utf8))
        exit(EXIT_FAILURE)
    }
}

let application = NSApplication.shared
let delegate = AkashaWindow()
application.setActivationPolicy(.regular)
application.delegate = delegate
application.run()
