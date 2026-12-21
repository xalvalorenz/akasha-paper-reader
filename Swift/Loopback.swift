// Swift fallback for the native macOS window. The view and its PDF worker use
// the same origin. Never bind a public interface, serve library files as static
// resources, or write the per-launch token to a file.
import Foundation
import Darwin

struct ReaderIssue: LocalizedError {
    let message: String
    init(_ text: String) { message = text }
    var errorDescription: String? { message }
}

final class LibraryLock {
    private let fd: Int32
    init(_ root: URL) throws {
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true,
                                                attributes: [.posixPermissions: 0o700])
        let info = try root.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
        guard info.isDirectory == true, info.isSymbolicLink != true else {
            throw ReaderIssue("请使用本账号的 Akasha 文件夹，不能使用符号链接。")
        }
        let path = root.appendingPathComponent("instance").path
        let handle = Darwin.open(path, O_CREAT | O_RDWR | O_CLOEXEC | O_NOFOLLOW, mode_t(0o600))
        guard handle >= 0 else { throw ReaderIssue("无法访问论文库锁文件，请检查文件权限。") }
        guard flock(handle, LOCK_EX | LOCK_NB) == 0 else {
            Darwin.close(handle)
            throw ReaderIssue("此论文库正在使用中。请先退出其他版本。若使用旧版网页窗口，请在旧版设置中选择“退出程序”。")
        }
        fd = handle
    }
    deinit { Darwin.close(fd) }
}

final class LoopbackServer {
    private let fd: Int32
    private let host: String
    private let key = UUID().uuidString + UUID().uuidString
    private let ui: URL
    private let store: PaperStore
    private let lock: LibraryLock
    private let actions = DispatchQueue(label: "local.akasha.swift.library")
    private let slots = DispatchSemaphore(value: 16)
    private let worker = DispatchQueue(label: "local.akasha.swift.client", attributes: .concurrent)
    private static let maxBody = 88 * 1024 * 1024
    private static let csp = "default-src 'self'; connect-src 'self'; frame-src 'none'; script-src 'self' 'wasm-unsafe-eval'; " +
        "style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' blob: data:; " +
        "worker-src 'self' blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
    var origin: String { "http://" + host }
    var entry: URL { URL(string: origin + "/#" + key)! }

    init(root: URL, resources: URL) throws {
        ui = resources.appendingPathComponent("ui", isDirectory: true).resolvingSymlinksInPath()
        guard FileManager.default.isReadableFile(atPath: ui.appendingPathComponent("index.html").path) else {
            throw ReaderIssue("应用缺少阅读界面资源。请使用完整源码重新构建。")
        }
        lock = try LibraryLock(root)
        store = try PaperStore(dir: root.appendingPathComponent("Papers", isDirectory: true),
                               samples: resources.appendingPathComponent("sample", isDirectory: true))
        let listener = socket(AF_INET, SOCK_STREAM, 0)
        guard listener >= 0 else { throw ReaderIssue("无法创建本机套接字。") }
        _ = fcntl(listener, F_SETFD, FD_CLOEXEC)
        var address = sockaddr_in()
        var size = socklen_t(MemoryLayout<sockaddr_in>.size)
        address.sin_len = UInt8(size)
        address.sin_family = sa_family_t(AF_INET)
        address.sin_addr.s_addr = inet_addr("127.0.0.1")
        address.sin_port = 0
        let bound = withUnsafeMutablePointer(to: &address) { pointer in
            pointer.withMemoryRebound(to: sockaddr.self, capacity: 1) { socketAddress in
                Darwin.bind(listener, socketAddress, size) == 0 &&
                Darwin.getsockname(listener, socketAddress, &size) == 0
            }
        }
        guard bound, Darwin.listen(listener, 16) == 0 else {
            Darwin.close(listener)
            throw ReaderIssue("无法在 127.0.0.1 启动本机论文服务。")
        }
        host = "127.0.0.1:\(UInt16(bigEndian: address.sin_port))"
        fd = listener
    }

    // Application lifetime owns this service. When the window closes, process
    // termination releases the listener, current connections and library lock.
    func start() {
        DispatchQueue(label: "local.akasha.swift.accept").async { [self] in
            while true {
                let client = Darwin.accept(fd, nil, nil)
                if client < 0 {
                    if errno == EINTR { continue }
                    break
                }
                if slots.wait(timeout: .now()) != .success {
                    Darwin.close(client)
                    continue
                }
                worker.async { [self] in
                    defer { Darwin.close(client); slots.signal() }
                    autoreleasepool { handle(client) }
                }
            }
        }
    }

    private func handle(_ client: Int32) {
        _ = fcntl(client, F_SETFD, FD_CLOEXEC)
        var flag: Int32 = 1
        var timeout = timeval(tv_sec: 45, tv_usec: 0)
        _ = setsockopt(client, SOL_SOCKET, SO_NOSIGPIPE, &flag, socklen_t(MemoryLayout<Int32>.size))
        _ = setsockopt(client, SOL_SOCKET, SO_RCVTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))
        _ = setsockopt(client, SOL_SOCKET, SO_SNDTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))
        do {
            try serve(client)
        } catch {
            let message = (error as? LocalizedError)?.errorDescription ?? error.localizedDescription
            let json = try? JSONSerialization.data(withJSONObject: ["error": message])
            reply(client, status: "400 Bad Request", mime: "application/json; charset=utf-8",
                  body: json ?? Data("{}".utf8))
        }
    }

    private func serve(_ client: Int32) throws {
        var received = Data()
        let separator = Data("\r\n\r\n".utf8)
        var scratch = [UInt8](repeating: 0, count: 64 * 1024)
        func receive() throws {
            let n = scratch.withUnsafeMutableBytes { buffer in
                Darwin.recv(client, buffer.baseAddress!, buffer.count, 0)
            }
            guard n > 0 else { throw ReaderIssue("本机连接中断，请重新操作。") }
            received.append(contentsOf: scratch.prefix(n))
        }
        while received.range(of: separator) == nil {
            guard received.count <= 32768 else { throw ReaderIssue("请求头过大。") }
            try receive()
        }
        guard let boundary = received.range(of: separator), boundary.lowerBound <= 32768,
              let block = String(data: received[..<boundary.lowerBound], encoding: .utf8) else {
            throw ReaderIssue("请求头无效。")
        }
        let lines = block.components(separatedBy: "\r\n")
        let request = lines[0].split(separator: " ")
        guard request.count == 3, request[1].hasPrefix("/") else { throw ReaderIssue("请求格式无效。") }
        var headers = [String:String]()
        for line in lines.dropFirst() {
            guard let colon = line.firstIndex(of: ":") else { throw ReaderIssue("请求头格式无效。") }
            let field = line[..<colon].lowercased()
            if headers[field] != nil && ["host","origin","content-length","x-akasha","sec-fetch-site","content-type"].contains(field) {
                throw ReaderIssue("重复请求头。")
            }
            headers[field] = String(line[line.index(after: colon)...]).trimmingCharacters(in: .whitespaces)
        }
        guard headers["host"] == host, (headers["origin"] ?? origin) == origin,
              headers["transfer-encoding"] == nil else { return denied(client) }
        guard let rawPath = request[1].split(separator: "?", maxSplits: 1).first,
              let path = String(rawPath).removingPercentEncoding else { return denied(client) }
        if path != "/api" {
            guard request[0] == "GET" else { return denied(client) }
            try asset(client, path: path)
            return
        }
        let media = (headers["content-type"] ?? "").components(separatedBy: ";")[0]
            .trimmingCharacters(in: .whitespaces).lowercased()
        guard request[0] == "POST", request[1] == "/api", headers["origin"] == origin,
              headers["x-akasha"] == key, headers["content-encoding"] == nil,
              (headers["sec-fetch-site"] ?? "same-origin") == "same-origin",
              media == "application/json" else { return denied(client) }
        guard let size = Int(headers["content-length"] ?? ""), (1...Self.maxBody).contains(size) else {
            throw ReaderIssue("请求过大或长度无效。")
        }
        if headers["expect"]?.lowercased() == "100-continue" {
            writeAll(client, Data("HTTP/1.1 100 Continue\r\n\r\n".utf8))
        }
        received.removeSubrange(0..<boundary.upperBound)
        while received.count < size { try receive() }
        guard received.count == size, let args = try JSONSerialization.jsonObject(with: received) as? [String: Any],
              let action = args["action"] as? String else { throw ReaderIssue("请求数据无效。") }
        let value = try actions.sync { try store.run(args) }
        if let binary = value as? Data {
            reply(client, mime: action == "backup" ? "application/zip" : "application/octet-stream", body: binary)
        } else {
            guard JSONSerialization.isValidJSONObject(value) else { throw ReaderIssue("无法生成响应。") }
            reply(client, mime: "application/json; charset=utf-8", body: try JSONSerialization.data(withJSONObject: value))
        }
    }

    private func asset(_ client: Int32, path: String) throws {
        let pieces = (path == "/" ? "/index.html" : path).split(separator: "/")
        guard !pieces.isEmpty, !path.contains("\0"), !pieces.contains(where: { $0 == "." || $0 == ".." }) else {
            return denied(client)
        }
        let target = pieces.reduce(ui) { $0.appendingPathComponent(String($1)) }
            .standardizedFileURL.resolvingSymlinksInPath()
        guard target.path.hasPrefix(ui.path + "/") else { return denied(client) }
        let types = ["js":"text/javascript", "mjs":"text/javascript", "css":"text/css",
                     "html":"text/html; charset=utf-8", "svg":"image/svg+xml", "wasm":"application/wasm",
                     "woff2":"font/woff2", "ttf":"font/ttf", "json":"application/json"]
        guard let data = try? Data(contentsOf: target, options: .mappedIfSafe) else {
            reply(client, status:"404 Not Found", mime:"text/plain", body: Data("Not found".utf8))
            return
        }
        reply(client, mime: types[target.pathExtension.lowercased()] ?? "application/octet-stream", body: data)
    }

    private func denied(_ client: Int32) {
        reply(client, status: "403 Forbidden", mime: "text/plain; charset=utf-8",
              body: Data("本机访问受限，请从虚空终端重新打开。".utf8))
    }
    private func reply(_ client: Int32, status: String = "200 OK", mime: String, body: Data) {
        let headers = ["HTTP/1.1 " + status, "Content-Type: " + mime, "Content-Length: \(body.count)",
                       "Content-Security-Policy: " + Self.csp, "Connection: close", "Cache-Control: no-store",
                       "Cross-Origin-Resource-Policy: same-origin", "X-Content-Type-Options: nosniff",
                       "X-Frame-Options: DENY", "Permissions-Policy: camera=(), microphone=(), geolocation=()",
                       "Referrer-Policy: no-referrer", "", ""]
        writeAll(client, Data(headers.joined(separator: "\r\n").utf8))
        writeAll(client, body)
    }
    private func writeAll(_ client: Int32, _ bytes: Data) {
        bytes.withUnsafeBytes { (buffer: UnsafeRawBufferPointer) -> Void in
            guard let start = buffer.baseAddress else { return }
            var sent = 0
            while sent < buffer.count {
                let n = Darwin.send(client, start.advanced(by: sent), buffer.count - sent, 0)
                if n < 0 && errno == EINTR { continue }
                if n <= 0 { return }
                sent += n
            }
        }
    }
}
