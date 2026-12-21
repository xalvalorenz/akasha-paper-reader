# 虚空终端 1.4.1 · 离线回归与复现

2026-12-21。Linux x86_64，Go 1.24.4，Python 3.12.16，Playwright 1.62.0，Chromium Headless Shell 151.0.7922.34，WPE WebKit 26.5，Node 24.24.0。完整操作及限制见 [验收说明](Verification141.md)。使用合成材料、进程内模拟传输、临时用户目录和两篇校验过版本的公开 PDF。未读取任何使用者的真实账号数据、上传材料或现有论文库。

| 检查 | 结果与范围 |
|---|---|
| Go | `go test -race` 通过 55 个顶层测试和 145 个子测试，零跳过。`go vet` 通过。包含旧流程、加密记录、拒绝、取消、一次操作共用一次密钥查询、续期写回、重启、授权隔离、截断、不重发与不覆盖 |
| 原生策略 | 使用 C 测试驱动模拟 7 种状态，核对类别与创建条件。没有调用系统钥匙串。Go 测试另注入模拟的父进程回复并检查原文件字节及工作密钥缓冲区 |
| 旧版对照与离线 | 两内核各复现两次旧版启动重复查询。1.4.1 状态查询、索引和登录取消按断言通过。`offline.py` 用回环拦截和本机服务，真实凭据逻辑由 Go 隔离测试覆盖 |
| 公开材料 | 两内核各 16 组检查通过。旧版 → 新版原地升级另各 3 组，覆盖真实 PDF 导入、修订三种状态、再次重启及 Markdown、HTML |
| 合成阅读 | 两内核各 10 组检查通过。六种导出、七分支、证据、笔记、预览和确认、32 页与 8 幅合成图、局部图文复核、拒绝、取消、权限不足、额度与退出 |
| 处理与排版 | 两内核的 `diagnostics.py`、`mathnodes.py` 通过。5 个 Node 脚本通过，含星号正负例、关系几何、原句与推断分离、图文流程及异常结果。`tests/replay.sh` 重放 8 种响应 |
| 依赖和签名 | 已有 233 个本地资源摘要全过。`go list -m all` 仅项目自身。Go 后台与原生主程序的 Intel 和 Apple 芯片切片均有 ad-hoc CodeDirectory，Linux 脚本检查代码页及指定槽摘要 |
| 未测 | 真机运行、macOS 安全对话框、钥匙串访问控制延续、WKWebView 和文件面板、Apple 验签、真实 OAuth、在线模型和用量、真实网络异常、Swift 备用构建、全篇数学语义与 OCR。应用未公证，未用 Developer ID 签名 |

组数为测试脚本打印的检查点，不能表示覆盖率或识别准确率。开发期间，WebKit 的短等待在并行导入时出现过超时。新版旧库对照脚本按公开测试采用 90 秒上限，业务断言保留。最终结果取自完整回归。两种内核与 macOS 原生窗口不是同一个测试环境。

## 复现

在解压的 AkashaSource 内执行。先按 [测试环境](../tests/e2e.md) 安装独立测试工具。运行 Go 竞态测试还需本地 C 编译器。不要用 `python -O`，不要指向个人库。以下测试阶段无需联网，也不要求账户。

```bash
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off PYTHONDONTWRITEBYTECODE=1
go test -race -count=1 -buildvcs=false ./...
go vet ./...
go list -m all
python3 licenses/verify-vendor.py
for script in tests/*.mjs; do node "$script" || exit 1; done
bash tests/replay.sh
testdir=$(mktemp -d)
cc -Wall -Wextra -Werror tests/vault_policy.c -o "$testdir/vault-policy" && "$testdir/vault-policy"
for engine in chromium webkit; do
  python3 tests/diagnostics.py "$engine" || exit 1
  python3 tests/mathnodes.py "$engine" || exit 1
  python3 tests/e2e.py "$engine" || exit 1
  python3 tests/offline.py "$engine" || exit 1
done
```

运行固定样例之前，准备 [1906.08039v2](https://arxiv.org/pdf/1906.08039v2) 与 [1607.01434v4](https://arxiv.org/pdf/1607.01434v4)。旧版对照另需原始 `Akasha-Source-1.4.0.zip`。文件不随包分发，摘要见验收说明。以下假设它们在当前用户的下载目录。脚本拒绝不匹配的归档与 PDF。若使用自备内核，设置 `AKASHA_CHROMIUM` 和 `AKASHA_WEBKIT`，诊断及节点测试可分别指定 `AKASHA_TEST_BROWSER`。

```bash
old="$HOME/Downloads/Akasha-Source-1.4.0.zip"
a="$HOME/Downloads/1906.08039v2.pdf"
b="$HOME/Downloads/1607.01434v4.pdf"
base=$(mktemp -d)
unzip -q "$old" -d "$base"
for engine in chromium webkit; do
  python3 tests/offline.py --baseline-140 "$base/AkashaSource" "$engine" || exit 1
  python3 tests/public_papers.py "$engine" "$a" "$b" || exit 1
  python3 tests/upgrade141.py "$engine" "$old" "$a" || exit 1
done
```

`public_papers.py` 在两篇文献进入临时库后检查实线实际几何方向及原文证据，并构造旧版索引、未建索引等测试情形。`upgrade141.py` 则从旧源码编译程序并由旧界面自行创建记录，不改磁盘 JSON 来实现跨版升级。

## 包和构建

将两份原始 ZIP 和清单放在同一个目录，由源码根目录执行 `python3 tools/verify_release.py "$HOME/Downloads"`，参数换为实际目录。脚本核对清单摘要、CRC、源码内容与权限、plist、应用文件摘要、授权声明及可执行架构。完整包内 `bash verify-mac.sh` 可在 Mac 上使用系统工具做只读复核。Linux 构建使用 Go 1.24.4、Zig 0.14.1、apple-codesign 0.29.0、Python 和 file，执行 `bash tools/cross/build.sh`。Linux 审查构建中 Objective-C 使用 `native/Interfaces.h` 与链接桩，未携带 Apple SDK。相同环境的复建结果与真机测试必须区分。

## 结果摘录

以下为运行输出中的用例名和结果，省去绝对路径、耗时及中间诊断行。两内核只合并相同的断言。

```text
PASS TestSIWCDeclineAndInstallIsolation
PASS TestSIWCRefreshScopeAndAtomicRotation
PASS TestSIWCLogoutPreservesOtherAccountAndClearsLocal
PASS TestPlanConfirmationRecheckAndNoPostReplay
PASS TestVaultPrivateFileAndIntegrity
PASS TestSIWCConcurrentRenewalAndNotBefore
PASS TestPlanDiagnosticPrivacy
PASS TestPlanLibraryPipeline
PASS TestReadingManual
PASS TestEvidenceFromSamples
PASS TestEditingProvenanceAndRevisions
PASS TestVisualsAndOriginalQuote
PASS TestLegacyLessonDoesNotOverwrite
PASS TestVaultOffline141
PASS TestVaultOutcomes141
PASS TestVaultSingleUse141
PASS TestVaultRoundTrip
PASS TestHubLibraryLifecycle
PASS TestHubLoopbackIsolation
PASS TestHubRejectsInvalidInput
PASS TestHubManualRoundTrip
PASS TestMigratePreviousPreferences
PASS TestCorruptRecordAndPreferences
PASS TestMissingSourceRepair
PASS TestLibrarySymlinkIsNotRead
PASS TestBackupIncludesOnlyLibraryFiles
PASS TestLoopbackBrowserBoundary
PASS TestLocalDirectoryBoundary
PASS TestBackupSettingsAllowlist
PASS TestReindex141PreserveAndRestart
PASS TestReindex141RefuseUnsafeChanges
PASS TestReindex141AmbiguousAnchors
PASS TestLocalOutline
PASS TestLocalGaps
PASS TestLocalTeX
PASS TestLocalCitationBoundary
PASS TestPlan131StreamingCompatibility
PASS TestPlan131Diagnostics
PASS TestPlan131BoundsAndTermination
PASS TestPlanCatalogAndInference
PASS TestPlanFailureAndRedaction
PASS TestPlanStreamTerminalRequired
PASS TestPlanValidationBeforeSending
PASS TestReferenceTitleBoundaries141
PASS TestReferenceSplitVersion141
PASS TestGraphEvidenceBothViews141
PASS TestReferenceDirectedLocalEvidence
PASS TestReferenceIdentityAndFrontMatter
PASS TestReferenceConflictAndVersion
PASS TestReferenceFormatsAndLimits
PASS TestRegression131Multimodal
PASS TestResearchMigrationAndSuggestions
PASS TestResearchGraphLifecycle
PASS TestSIWCStrictCallback
PASS TestSIWCOfflineSignInAndRotate
OK  233 local files verified.
PASS evidence, formulas, step gaps, reference provenance
PASS citation-only arrows, provenance, versions, stale edges, hint suppression, reverse and parallel tracks
PASS layout: inline and display, scripts, styles, mixed-size limits, footnotes vs stars, context, uncertainty, source stability and KaTeX
PASS page range, scan fallback, candidate count, prompt size and private data exclusions
PASS KaTeX, reordered response, uncertainty and 29 invalid/unsafe/truncated results
PASS mock UI preview, double-click, cancel, stale revision, incomplete response, explicit second confirmation
PASS inline math: local symbols, scripts, delimiters, identifier/quote preservation, KaTeX safety and Markdown
PASS statuses
PASS chromium synthetic PDF, physical page sequence, visual flags, sparse text, encoding warnings, safe quote highlight, no external requests
PASS chromium 151.0.7922.34 15 KaTeX map labels, active hit boxes, XML fallback, no external requests
PASS webkit synthetic PDF, physical page sequence, visual flags, sparse text, encoding warnings, safe quote highlight, no external requests
PASS webkit 26.5 15 KaTeX map labels, active hit boxes, XML fallback, no external requests

offline.py
TEST chromium 151.0.7922.34
TEST webkit 26.5
REPRODUCED 1.4.0 mock denial: status calls +2 on boot, +2 in settings, +2 on mode selection, twice
PASS plan restarts, offline PDF reindex, notes, import, denial / cancellation, explicit retry, local-only status
PASS mock login failure and aborted login, no status retry or new submission

public_papers.py
TEST chromium 151.0.7922.34 all
TEST webkit 26.5 all
PASS source only, [15] unresolved with exact original page and excerpt
COUNT source 1066 low 287
COUNT target 1595 low 463
PASS neutral filenames, two original public PDFs, 32 physical pages each, seven branches
PASS [15] from 1906.08039v2 to 1607.01434v4 by base identifier, citation version unspecified
PASS graph arrow A to B in both center views, 22 unmatched, no duplicate hint, page-31 links
PASS physical pages 31 and 4, exact quote and theorem mention highlights, PDF image backlinks
PASS ignore and restore reference after restarting service
PASS equation (4) through map node, proof, two-paper evidence table and table Markdown
PASS Proposition 2 inline hypothesis, Fourier moment, equation (4) terms and page-4 highlight geometry
PASS Markdown formula text, rendered offline HTML, private note boundary
PASS no author/footnote candidates on page 1, rho, (3) and max display boxes plus MathML limits on page 4
PASS low-confidence max revision survives service restart with original LaTeX and note
PASS simulated v1 index to v2, previous candidate and revision retained, rendered HTML and Markdown after restart
PASS formula correction persisted after restart and original candidate restored
PASS reference revision synchronized after formula edit with no paper reload
PASS simulated unindexed record rebuilt automatically without changing text, note or analysis
PASS original PDFs, note, page text and seven-branch analysis preserved, no external or account requests

upgrade141.py
TEST chromium 151.0.7922.34 upgrade 1.4.0 to 1.4.1
TEST webkit 26.5 upgrade 1.4.0 to 1.4.1
PASS baseline 1.4.0 reproduced author marker and split max, UI edit survived service restart
PASS same library in 1.4.1, old and new candidates, edit and anchor retained, author markers filtered
PASS 1.4.1 restart, Markdown and offline HTML exports, no account or off-origin requests

e2e.py
TEST chromium 151.0.7922.34
TEST webkit 26.5
PASS page marker saved and linked to original
PASS guide, PDF checks, rendering, proof links, folding, edits, manual Q&A and JSON
PASS six exports, original bytes, page validation, backup boundary
PASS evidence matrix, Markdown, citation vs. suggestion and back link
PASS restart, data persistence, duplicate and invalid PDF
PASS invalid map, discard, stale revision and explicit local apply
PASS mock denial, missing permission, login, cancel, approved scope, follow-up
PASS one-page text and JPEG review, preview, privacy, stop, discard, confirmed suggestion only
PASS 32 synthetic pages, eight images, safe errors, cancellation and no auto-retry
PASS TeX/TXT/MD import without submission, mock limit and logout, no off-origin requests
```
