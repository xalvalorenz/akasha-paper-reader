// Local Swift build. A single queue serves all requests while the app holds
// Akasha/instance. Records are compatible with the primary Mac build.
import Foundation
import CryptoKit

private struct PaperFailure: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

private func cleanPaperText(_ value: Any?) -> String {
    return (value as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
}

final class PaperStore {
    typealias Row = [String: Any]
    private let fm = FileManager.default
    private let dir: URL
    private let branchIDs = ["origin", "idea", "method", "proof", "result", "future", "related"]
    private var papers = [String: Row]()
    private var issues = [String]()
    private var fullPreferences = Row()
    private var preferences: Row = [
        "engine": "manual", "version": 3, "last": "barron", "model": "",
        "auto": false, "relate": false,
        "focus": "解释问题来源、方法动机和各项假设的用途。分步写出证明，核实常数对维数的依赖。有依据时比较 TNN、秩复杂度与 Barron 空间。"
    ]

    init(dir: URL, samples: URL) throws {
        self.dir = dir
        try fm.createDirectory(at: dir, withIntermediateDirectories: true,
                               attributes: [.posixPermissions: 0o700])
        let info = try dir.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
        guard info.isDirectory == true, info.isSymbolicLink != true else {
            throw PaperFailure("论文库目录不正确，请检查 Papers 文件夹。")
        }
        let prefs = file("preferences.json")
        if fm.fileExists(atPath: prefs.path) {
            let existing = try readObject(prefs)
            if (existing["version"] as? Int ?? 0) > 3 {
                throw PaperFailure("此论文库由更新版本的应用创建，请使用相应版本打开。")
            }
            if existing["engine"] as? String == "plan" {
                for key in ["engine", "last", "model", "focus", "auto", "relate", "version"] {
                    fullPreferences[key] = existing[key]
                }
            }
            for key in ["engine", "last", "model", "focus"] {
                if let value = existing[key] as? String { preferences[key] = value }
            }
            for key in ["auto", "relate"] {
                if let value = existing[key] as? Bool { preferences[key] = value }
            }
            if preferences["engine"] as? String != "local" { preferences["engine"] = "manual" }
            if !fullPreferences.isEmpty && existing["fallbackEngine"] as? String == "local" {
                preferences["engine"] = "local"
            }
        } else {
            let entries = try fm.contentsOfDirectory(atPath: dir.path)
            let fresh = !entries.contains { valid(($0 as NSString).deletingPathExtension) }
            for (n, id) in ["barron", "tensor"].enumerated() where fresh {
                guard !fm.fileExists(atPath: file(id + ".json").path),
                      !fm.fileExists(atPath: file(id + ".source").path) else { continue }
                let src = try Data(contentsOf: samples.appendingPathComponent(id + ".md"))
                let map = try readObject(samples.appendingPathComponent(id + ".json"))
                let text = String(decoding: src, as: UTF8.self)
                let pages = text.components(separatedBy: "\u{c}")
                try create(id: id, name: id + ".md", bytes: src, pages: pages,
                           analysis: map, mode: "sample", order: n)
            }
            try write(preferences, to: prefs)
        }
        for name in try fm.contentsOfDirectory(atPath: dir.path) where name.hasSuffix(".json") {
            let id = String(name.dropLast(5))
            guard valid(id) else { continue }
            do {
                let paper = try read(id)
                papers[id] = index(paper)
            } catch {
                issues.append(name + " 记录无效，已保留原文件。")
            }
        }
    }

    private func valid(_ id: String) -> Bool {
        return id == "barron" || id == "tensor" ||
            (id.utf8.count == 32 && id.utf8.allSatisfy { ($0 >= 48 && $0 <= 57) || ($0 >= 97 && $0 <= 102) })
    }

    private func file(_ name: String) -> URL { dir.appendingPathComponent(name) }

    private func regular(_ url: URL) throws {
        let attr = try url.resourceValues(forKeys: [.isRegularFileKey, .isSymbolicLinkKey])
        guard attr.isRegularFile == true, attr.isSymbolicLink != true else {
            throw PaperFailure("文件异常，已停止读取 " + url.lastPathComponent)
        }
    }

    private func readObject(_ url: URL) throws -> Row {
        try regular(url)
        let bytes = try Data(contentsOf: url)
        guard let object = try JSONSerialization.jsonObject(with: bytes) as? Row else {
            throw PaperFailure("请检查 " + url.lastPathComponent + " 的数据格式。")
        }
        return object
    }

    private func write(_ object: Row, to url: URL) throws {
        if fm.fileExists(atPath: url.path) { try regular(url) }
        let bytes = try JSONSerialization.data(withJSONObject: object)
        try bytes.write(to: url, options: .atomic)
    }

    private func read(_ id: String) throws -> Row {
        guard valid(id) else { throw PaperFailure("论文编号无效，请重新选择论文。") }
        let record = try readObject(file(id + ".json"))
        guard record["id"] as? String == id, record["name"] is String,
              record["mode"] is String, record["added"] is NSNumber,
              let pages = record["pages"] as? [String], !pages.isEmpty,
              let a = record["data"] as? Row, a["title"] is String,
              let branches = a["branches"] as? [Row], branches.count == 7,
              branches.map({ cleanPaperText($0["id"]) }) == branchIDs,
              branches.allSatisfy({ ($0["items"] as? [Row])?.isEmpty == false }) else {
            throw PaperFailure("论文记录损坏，请从备份恢复。")
        }
        return record
    }

    private func index(_ record: Row) -> Row {
        var result = Row()
        for key in ["id", "added", "name", "mode", "star"] { result[key] = record[key] }
        let a = record["data"] as? Row ?? [:]
        for key in ["title", "shortTitle", "authors", "year", "tags", "summary", "links"] {
            result[key] = a[key]
        }
        let pages = record["pages"] as? [String] ?? []
        result["count"] = pages.count
        var hits = [String: Bool]()
        var pageText = [Int: String]()
        for link in a["links"] as? [Row] ?? [] {
            guard let n = link["page"] as? Int, n > 0, n <= pages.count,
                  let other = link["id"] as? String else { continue }
            let quote = cleanPaperText(link["quote"]).filter { !$0.isWhitespace }
            guard quote.unicodeScalars.count >= 8 else { continue }
            if pageText[n] == nil { pageText[n] = pages[n - 1].filter { !$0.isWhitespace } }
            if pageText[n]?.range(of: quote, options: .literal) != nil { hits[other] = true }
        }
        result["hits"] = hits
        let answered = (record["chat"] as? [Row])?.isEmpty == false
        result["notes"] = !cleanPaperText(record["note"]).isEmpty || answered
        return result
    }

    private func listing() -> Row {
        let rows = papers.values.sorted {
            ($0["added"] as? NSNumber ?? 0).int64Value > ($1["added"] as? NSNumber ?? 0).int64Value
        }
        var warnings = issues
        for id in papers.keys where !fm.fileExists(atPath: file(id + ".source").path) {
            warnings.append("《" + cleanPaperText(papers[id]?["title"]) + "》缺少原件副本。重新导入同一文件可恢复。")
        }
        return ["papers": rows, "config": preferences, "dir": dir.path,
                "supportsPlan": false, "warnings": warnings]
    }

    private func save(_ record: Row, id: String) throws {
        try write(record, to: file(id + ".json"))
        papers[id] = index(record)
    }

    private func create(id: String, name: String, bytes: Data, pages: [String],
                        analysis: Row, mode: String, order: Int = 0, visuals: [Int]? = nil) throws {
        var record: Row = [
            "id": id, "name": name, "pages": pages, "data": analysis, "mode": mode,
            "added": Int64(Date().timeIntervalSince1970 * 1000) - Int64(order),
            "star": false, "chat": [Row](), "note": "", "revision": 0
        ]
        if let flags = visuals { record["visuals"] = flags }
        guard !fm.fileExists(atPath: file(id + ".json").path) else {
            throw PaperFailure("已有同编号的论文文件，请检查论文库。原文件已保留。")
        }
        let created = try ensureSource(id, bytes)
        do { try save(record, id: id) }
        catch {
            if created { try? fm.removeItem(at: file(id + ".source")) }
            throw error
        }
    }

    private func ensureSource(_ id: String, _ bytes: Data) throws -> Bool {
        let src = file(id + ".source")
        if fm.fileExists(atPath: src.path) {
            try regular(src)
            guard try Data(contentsOf: src) == bytes else {
                throw PaperFailure("论文库中的原件与本次文件不同。请先备份并检查本机存储。")
            }
            return false
        }
        try bytes.write(to: src, options: .atomic)
        return true
    }

    private func add(_ q: Row) throws -> Row {
        let name = (cleanPaperText(q["name"]) as NSString).lastPathComponent
        let ext = (name as NSString).pathExtension.lowercased()
        guard ["pdf", "md", "tex", "txt"].contains(ext) else {
            throw PaperFailure("支持 PDF、TeX、Markdown 和 TXT。")
        }
        guard let pages = q["pages"] as? [String], (1...500).contains(pages.count),
              let input = q["file"] as? String, let src = Data(base64Encoded: input),
              !src.isEmpty, src.count <= 32 * 1048576 else {
            throw PaperFailure("文件无效，或超过 32 MiB、500 页的限制。")
        }
        guard pages.reduce(0, { $0 + $1.utf8.count }) <= 10 * 1048576 else {
            throw PaperFailure("提取的正文超过 10 MiB，请分章导入。")
        }
        if ext == "pdf" {
            guard Data(src.prefix(1024)).range(of: Data("%PDF-".utf8)) != nil else {
                throw PaperFailure("无法识别此 PDF 文件，请检查原件。")
            }
        } else if cleanPaperText(String(data: src, encoding: .utf8)).isEmpty {
            throw PaperFailure("请使用包含正文的 UTF-8 文本文件。")
        }
        let visuals = q["visuals"] as? [Int]
        if q["visuals"] != nil, !(q["visuals"] is NSNull) {
            guard let flags = visuals, flags.count == pages.count,
                  flags.allSatisfy({ (-1...3).contains($0) }) else {
                throw PaperFailure("图文检测数据无效，请重新导入。")
            }
        }
        let id = SHA256.hash(data: src).prefix(16).map { String(format: "%02x", $0) }.joined()
        if papers[id] != nil {
            _ = try read(id)
            let restored = try ensureSource(id, src)
            return ["duplicate": true, "id": id, "restored": restored]
        }
        let title = cleanPaperText(q["title"])
        let map = outline(title: title.isEmpty ? name : title,
                          authors: cleanPaperText(q["authors"]), pages: pages)
        try create(id: id, name: name, bytes: src, pages: pages, analysis: map, mode: "local", visuals: visuals)
        return ["id": id, "duplicate": false]
    }

    // Extract local verbatim excerpts only. No text generation or remote calls.
    private func outline(title: String, authors: String, pages: [String]) -> Row {
        let cues = [
            ["abstract", "introduction", "we study", "problem statement", "摘要", "引言", "背景", "问题"],
            ["motivation", "motivated", "inspired", "key idea", "intuition", "动机", "思路", "启发", "思想"],
            ["method", "algorithm", "we propose", "definition", "定义", "方法", "算法", "假设", "构造"],
            ["theorem", "proposition", "proof", "lemma", "corollary", "定理", "命题", "引理", "证明", "推论"],
            ["conclusion", "main result", "we prove", "we show", "结论", "本文证明", "结果"],
            ["future", "outlook", "open question", "limitation", "展望", "今后", "尚待", "值得进一步"],
            ["related work", "previous work", "et al.", "references", "\\cite", "已有工作", "文献", "相关研究"]
        ]
        let labels = ["问题摘录", "动机摘录", "方法摘录", "定理与证明摘录", "结论摘录", "展望摘录", "文献摘录"]
        var branches = [Row]()
        for i in branchIDs.indices {
            var items = [Row]()
            for (n, page) in pages.enumerated() {
                guard let first = cues[i].compactMap({ word -> String.Index? in
                    page.range(of: word, options: .caseInsensitive)?.lowerBound
                }).min() else { continue }
                let text = cleanPaperText(String(page[first...].prefix(i == 3 ? 1800 : 480)))
                let headline = String(text.prefix(22)).replacingOccurrences(of: "\n", with: " ")
                items.append(["title": headline, "body": text, "source": "本地关键词摘录",
                              "basis": "原文", "page": n + 1])
                if items.count >= (i == 3 ? 12 : 3) { break }
            }
            if items.isEmpty {
                items = [["title": "待核对", "body": "未定位到原文片段，请查看原件或手动导入精读结果。",
                          "source": "本地关键词摘录", "basis": "待核对", "page": 0]]
            }
            branches.append(["id": branchIDs[i], "label": labels[i], "items": items])
        }
        let sample = (title + " " + pages.prefix(2).joined(separator: " ")).lowercased()
        let topics = ["Barron", "Hilbert", "Fourier", "Hölder", "Sobolev", "TNN", "ReLU",
                      "PINN", "Monte Carlo", "神经网络", "张量积", "逼近误差", "秩复杂度", "分离秩"]
        let tags = Array(topics.filter { sample.contains($0.lowercased()) }.prefix(6))
        let lead = pages.first(where: { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }) ?? ""
        let summary = lead.isEmpty ? "未找到可读文字，请查看原件。" : "本地摘录 · " + String(lead.prefix(220))
        return ["title": title, "shortTitle": String(title.prefix(14)), "authors": authors,
                "year": "", "tags": tags, "summary": summary, "branches": branches, "links": [Row]()]
    }

    private func parseMap(_ text: String, id: String, total: Int) throws -> Row {
        var raw = cleanPaperText(text.trimmingCharacters(in: CharacterSet(charactersIn: "\u{feff}")))
        guard raw.utf8.count <= 4 * 1048576 else { throw PaperFailure("导图 JSON 须小于 4 MiB。") }
        if raw.hasPrefix("```"), raw.hasSuffix("```"),
           let newline = raw.firstIndex(of: "\n") {
            let head = String(raw[..<newline]).lowercased().trimmingCharacters(in: .whitespacesAndNewlines)
            if head == "```json" || head == "```" {
                raw = String(raw[raw.index(after: newline)...].dropLast(3))
            }
        }
        let object = try? JSONSerialization.jsonObject(with: Data(raw.utf8))
        guard let map = object as? Row else {
            throw PaperFailure("请输入一个完整的导图 JSON 对象。公式中的反斜线需要写两次。")
        }
        func requireKeys(_ row: Row, _ names: [String]) throws {
            if let bad = row.keys.first(where: { !names.contains($0) }) {
                throw PaperFailure("导图含有未知字段 \(bad)，请按模板检查。")
            }
        }
        try requireKeys(map, ["title", "shortTitle", "authors", "year", "summary", "tags", "branches", "links"])
        let title = cleanPaperText(map["title"])
        let summary = cleanPaperText(map["summary"])
        guard !title.isEmpty, !summary.isEmpty, let rawBranches = map["branches"] as? [Row],
              rawBranches.count == 7 else { throw PaperFailure("导图须含有标题、摘要和七个完整分支。") }
        let short = cleanPaperText(map["shortTitle"])
        let bases = ["原文", "推导", "推测", "待核对"]
        var branches = [Row]()
        for identifier in branchIDs {
            guard let branch = rawBranches.first(where: { cleanPaperText($0["id"]) == identifier }),
                  let items = branch["items"] as? [Row], !items.isEmpty,
                  !cleanPaperText(branch["label"]).isEmpty else {
                throw PaperFailure("分支 \(identifier) 缺少标签或条目，请核对模板。")
            }
            try requireKeys(branch, ["id", "label", "items"])
            var cleaned = [Row]()
            for (i, item) in items.enumerated() {
                let extras = ["quote", "step", "assumption", "reason", "uncertainty"]
                try requireKeys(item, ["title", "body", "source", "basis", "page"] + extras)
                let name = cleanPaperText(item["title"])
                let body = cleanPaperText(item["body"])
                var basis = cleanPaperText(item["basis"])
                guard !name.isEmpty, !body.isEmpty, bases.contains(basis),
                      body.rangeOfCharacter(from: CharacterSet(charactersIn: "\u{0}\u{8}\u{c}")) == nil else {
                    throw PaperFailure("请检查 \(identifier) 第 \(i + 1) 项的标题、正文、公式转义和依据。")
                }
                var page = item["page"] as? Int ?? 0
                if item["page"] != nil && !(item["page"] is Int) {
                    throw PaperFailure("\(identifier) 第 \(i + 1) 项的页码应为整数。")
                }
                if page < 0 || page > total { page = 0; basis = "待核对" }
                var row: Row = ["title": name, "body": body, "basis": basis, "page": page,
                                "source": cleanPaperText(item["source"])]
                for field in extras where item[field] != nil {
                    guard let value = item[field] as? String else { throw PaperFailure("证明和引文字段须为字符串。") }
                    if field == "quote" && value.unicodeScalars.count > 600 { throw PaperFailure("引文超过 600 字。") }
                    row[field] = value
                }
                cleaned.append(row)
            }
            branches.append(["id": identifier, "label": cleanPaperText(branch["label"]), "items": cleaned])
        }
        if map["links"] != nil && !(map["links"] is [Row]) { throw PaperFailure("links 应为数组。") }
        if map["tags"] != nil && !(map["tags"] is [String]) { throw PaperFailure("tags 应为字符串数组。") }
        var links = [Row]()
        var seen = Set([id])
        for link in map["links"] as? [Row] ?? [] {
            try requireKeys(link, ["id", "kind", "reason", "quote", "page"])
            let other = cleanPaperText(link["id"])
            let kind = cleanPaperText(link["kind"])
            let reason = cleanPaperText(link["reason"])
            guard !other.isEmpty, !kind.isEmpty, !reason.isEmpty else {
                throw PaperFailure("论文关系缺少 id、kind 或 reason。无关联请将 links 设为空数组。")
            }
            if papers[other] != nil && seen.insert(other).inserted {
                var output: Row = ["id": other, "kind": kind, "reason": reason]
                if link["quote"] != nil {
                    guard let quote = link["quote"] as? String, quote.unicodeScalars.count <= 600 else {
                        throw PaperFailure("论文关系引文须为不超过 600 字的字符串。")
                    }
                    output["quote"] = quote
                }
                if link["page"] != nil {
                    guard let n = link["page"] as? Int else { throw PaperFailure("论文关系页号应为整数。") }
                    output["page"] = n > 0 && n <= total ? n : 0
                }
                links.append(output)
            }
        }
        return ["title": title, "shortTitle": short.isEmpty ? title : short, "summary": summary,
                "authors": cleanPaperText(map["authors"]), "year": cleanPaperText(map["year"]),
                "tags": map["tags"] as? [String] ?? [], "links": links, "branches": branches]
    }

    private func backup() throws -> Data {
        guard issues.isEmpty else { throw PaperFailure("有论文记录未能读取，请先备份整个 Papers 文件夹。") }
        let temp = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try fm.createDirectory(at: temp, withIntermediateDirectories: true,
                               attributes: [.posixPermissions: 0o700])
        defer { try? fm.removeItem(at: temp) }
        let folder = temp.appendingPathComponent("Papers")
        try fm.createDirectory(at: folder, withIntermediateDirectories: false)
        let names = ["preferences.json"] + papers.keys.flatMap { [$0 + ".json", $0 + ".source"] }
        for name in names {
            let src = file(name)
            try regular(src)
            let destination = folder.appendingPathComponent(name)
            if name == "preferences.json" {
                let persisted = try readObject(src)
                var allowed = Row()
                for field in ["version", "focus", "model", "engine", "auto", "relate", "last", "fallbackEngine"] {
                    allowed[field] = persisted[field]
                }
                try write(allowed, to: destination)
            } else {
                try fm.copyItem(at: src, to: destination)
            }
        }
        let zip = temp.appendingPathComponent("backup.zip")
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/ditto")
        process.arguments = ["-c", "-k", "--norsrc", "--keepParent", folder.path, zip.path]
        try process.run()
        process.waitUntilExit()
        guard process.terminationStatus == 0 else { throw PaperFailure("未能创建备份，请检查可用磁盘空间。") }
        return try Data(contentsOf: zip)
    }

    // Preserve a full-build login preference and model across fallback sessions.
    // No login state is read, checked, or inferred by this build.
    private func saveSettings(_ update: Row) throws {
        var stored = update
        if !fullPreferences.isEmpty {
            stored = fullPreferences
            for key in ["last", "auto", "relate", "focus"] { stored[key] = update[key] }
            stored["fallbackEngine"] = update["engine"]
        }
        try write(stored, to: file("preferences.json"))
        preferences = update
    }

    func run(_ request: [String: Any]) throws -> Any {
        let q = request
        let action = cleanPaperText(q["action"])
        switch action {
        case "init": return listing()
        case "import": return try add(q)
        case "quit": return Row()
        case "backup": return try backup()
        case "settings":
            let engine = cleanPaperText(q["engine"])
            let focus = cleanPaperText(q["focus"])
            guard ["manual", "local"].contains(engine), focus.utf8.count <= 10000 else {
                throw PaperFailure("请检查精读方式和研究关注点的长度。")
            }
            var update = preferences
            update["engine"] = engine
            update["focus"] = focus
            update["auto"] = q["auto"] as? Bool ?? false
            update["relate"] = q["relate"] as? Bool ?? false
            try saveSettings(update)
            return listing()
        default: break
        }

        let id = cleanPaperText(q["id"])
        guard valid(id), papers[id] != nil else { throw PaperFailure("找不到该论文，请重新选择。") }
        if action == "source" {
            let url = file(id + ".source")
            try regular(url)
            return try Data(contentsOf: url)
        }
        var paper = try read(id)
        let revision = paper["revision"] as? Int ?? 0
        if action == "apply" || action == "answer" {
            guard q["revision"] as? Int == revision else {
                throw PaperFailure("导图已更新，请重新打开论文再导入。")
            }
        }
        switch action {
        case "load":
            if (q["peek"] as? Bool) != true, preferences["last"] as? String != id {
                var update = preferences
                update["last"] = id
                try saveSettings(update)
            }
            return paper
        case "star": paper["star"] = q["star"] as? Bool ?? false
        case "note": paper["note"] = q["note"] as? String ?? ""
        case "rename":
            let title = cleanPaperText(q["title"])
            guard !title.isEmpty, var a = paper["data"] as? Row else {
                throw PaperFailure("请输入题名。")
            }
            a["title"] = title
            a["shortTitle"] = String(title.prefix(20))
            a["authors"] = cleanPaperText(q["authors"])
            paper["data"] = a
            paper["revision"] = revision + 1
        case "answer":
            let question = cleanPaperText(q["question"])
            let answer = cleanPaperText(q["raw"])
            guard !question.isEmpty, !answer.isEmpty, question.utf8.count <= 32000,
                  answer.utf8.count <= 4 * 1048576, !answer.contains("\u{0}") else {
                throw PaperFailure("请填写问题和完整回答。问题最多 32,000 字节，回答最多 4 MiB。")
            }
            var history = paper["chat"] as? [Row] ?? []
            history.append(["q": question, "a": answer])
            paper["chat"] = history
        case "apply":
            let total = (paper["pages"] as? [String])?.count ?? 0
            paper["data"] = try parseMap(q["raw"] as? String ?? "", id: id, total: total)
            if q["mode"] as? String != "edit" { paper["mode"] = "manual" }
            paper["revision"] = revision + 1
        case "remove":
            let src = file(id + ".source")
            let metadata = file(id + ".json")
            let temp = file("." + UUID().uuidString + ".removing")
            try fm.moveItem(at: metadata, to: temp)
            do {
                if fm.fileExists(atPath: src.path) {
                    try regular(src)
                    try fm.removeItem(at: src)
                }
            } catch {
                try fm.moveItem(at: temp, to: metadata)
                throw error
            }
            papers.removeValue(forKey: id)
            try fm.removeItem(at: temp)
            return listing()
        default: throw PaperFailure("不支持此操作。")
        }
        try save(paper, id: id)
        if action == "apply" || action == "answer" { return paper }
        return index(paper)
    }
}

extension PaperStore {
    // The build check operates solely on a fresh disposable directory.
    static func selfTest(samples: URL) throws {
        let fm = FileManager.default
        let temp = fm.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        let folder = temp.appendingPathComponent("Papers")
        let store = try PaperStore(dir: folder, samples: samples)
        defer { try? fm.removeItem(at: temp) }
        let text = "摘要\n方法\n定理 1\n证明\n结论\n未来工作\n参考文献"
        let bytes = Data(text.utf8)
        let request: Row = ["action": "import", "name": "export.md",
                            "pages": [text], "file": bytes.base64EncodedString()]
        guard store.papers.count == 2,
              let imported = try store.run(request) as? Row, let id = imported["id"] as? String,
              let again = try store.run(request) as? Row, again["duplicate"] as? Bool == true,
              let saved = try store.run(["action": "source", "id": id]) as? Data, saved == bytes else {
            throw PaperFailure("临时论文库的测试导入或原件校验失败。")
        }
        _ = try store.run(["action": "note", "id": id, "note": "临时笔记"])
        _ = try store.run(["action": "star", "id": id, "star": true])
        let invalid: Row = ["action": "apply", "id": id, "raw": "{}", "revision": 0]
        if (try? store.run(invalid)) != nil { throw PaperFailure("无效导图未被拒绝。") }
        let json = try String(contentsOf: samples.appendingPathComponent("barron.json"), encoding: .utf8)
        _ = try store.run(["action": "apply", "id": id, "raw": json, "revision": 0])
        _ = try store.run(["action": "answer", "id": id, "question": "测试问题",
                           "raw": "测试回答", "revision": 1])
        let other = try PaperStore(dir: folder, samples: samples)
        let record = try other.read(id)
        guard record["revision"] as? Int == 1, record["note"] as? String == "临时笔记",
              record["star"] as? Bool == true, (record["chat"] as? [Row])?.count == 1,
              let zip = try other.run(["action":"backup"]) as? Data,
              zip.starts(with: [0x50, 0x4b]) else { throw PaperFailure("测试记录重载或备份失败。") }
        let previous = other.preferences["last"] as? String
        _ = try other.run(["action": "load", "id": id, "peek": true])
        guard (other.preferences["last"] as? String) == previous,
              var edited = record["data"] as? Row else { throw PaperFailure("临时预览改变了阅读进度。") }
        edited["links"] = [["id": "tensor", "kind": "待核验", "reason": "测试", "page": 1,
                            "quote": "摘要 方法 定理 1 证明"]]
        let changed = try JSONSerialization.data(withJSONObject: edited)
        _ = try other.run(["action": "apply", "id": id, "mode": "edit", "revision": 1,
                           "raw": String(decoding: changed, as: UTF8.self)])
        let hits = other.papers[id]?["hits"] as? [String: Bool]
        guard hits?["tensor"] == true else { throw PaperFailure("临时引文匹配失败。") }
        _ = try other.run(["action": "remove", "id": id])
        guard other.papers.count == 2 else { throw PaperFailure("测试记录未能移除。") }
    }
}
