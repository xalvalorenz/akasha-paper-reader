# 虚空终端 1.3.1 · 自动精读故障审查与离线验证

审查日期为 2026-12-21。对照对象为现有 1.3.0 代码、脱敏现象和公开文档。没有接触用户的授权文件、回调、论文或资料库，没有访问真实身份服务或模型服务。本次修订处理客户端能确认的问题。线上故障原因尚不能确定。

## 旧提示能证明什么

`plan.go` 中 `planClient.request` 仅在 HTTP 200 时返回响应供 `planClient.read` 继续处理。用户报告的精确文案仅在后者检查 Content-Type 时产生，位于 `readPlanStream` 调用之前。Go 的 MIME 解析本来就能处理合法的大小写变化和 charset 参数。因此，如果运行的版本与基线一致，可确认本次响应提供给程序的 HTTP 状态为 200，且解析后的类型没有被识别为 text/event-stream。旧版并未记录命中的具体类型，也没有读正文来区分 JSON、HTML、空响应和被错标的事件流。

这条提示不能判定是客户端、服务端或中间环节造成，更不能证明命中用量限制。选中一个目录可见的模型，并不说明它接受某种具体输入。周余额不会告诉客户端某个具体请求的失败原因。未收到可用结果也不代表服务端未处理或未计量。不得依据此错误重发材料。

## 逐项对照

| 项目 | 公开要求与代码检查 |
|---|---|
| 登录 | [注册与登录](https://developers.openai.com/siwc/token-sharing-open-source/sign-in)和[会话](https://developers.openai.com/siwc/token-sharing-open-source/profiles-and-sessions)定义首次动态注册、按安装保持的主机标识、已签发客户端 ID 的复用、一次性的 state/nonce/S256 PKCE 和身份校验。现有 siwc.go、siwc_oauth.go 实现相关流程，套餐权限取决于实际授予的 chatgpt.tokens.use.direct。未发现该提示需要改换登录方法的依据。 |
| 调用 | [套餐模型与推理](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference)要求使用当前授权的 Bearer 令牌，GET /v1/models 提供可选模型，提交目录中的 slug 至公开 POST /v1/responses。account.go、plan.go 当前采用该路由与选模方式。 |
| 请求 | [预览限制](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations)要求 input 数组、store=false、stream=true。现有请求没有设置不支持的参数。用户文字及 JPEG data URL 位于 input_text、input_image 内容项中。[图像输入](https://developers.openai.com/api/docs/guides/images-vision)说明 detail 可省略，默认值为 auto。上述不代表具体账号下某模型支持这批图片或上下文规模。 |
| 流与完成 | [流说明](https://developers.openai.com/api/docs/guides/streaming-responses/)和套餐文档要求以 response.completed 确认完整结果。response.output_text.done、[DONE]、HTTP 200、已收部分文字或单个非流 JSON 对象均不能代替终态。response.failed、response.incomplete、error、拒绝与受取消的请求分别停止。 |
| 传输格式 | [SSE 规范](https://html.spec.whatwg.org/multipage/server-sent-events.html#parsing-an-event-stream)允许开头的 UTF-8 BOM、CRLF、LF 和单 CR 换行，多行 data 拼接。流在事件分隔空行前截断时丢弃未完成事件。旧实现的扫描器缺失单 CR 及开头 BOM 兼容。这是静态查出的解析缺口，不能解释读取事件之前的旧报错。 |
| 错误 | [错误与恢复](https://developers.openai.com/siwc/token-sharing-open-source/errors-and-recovery)区分 detail 形状和结构化 error.code、error.param。subscription_sharing_usage_limit_exceeded 才支持“本次适用的用量限制”，这也无法区分周上限还是应用上限。subscription_sharing_usage_unavailable 表示暂时无法核实。错误可以在 HTTP 层或流内出现。没有明确错误码的 429 仅表明请求受限。 |
| 依赖与许可 | 运行 python3 licenses/verify-vendor.py 已通过 233 项本地摘要检查。禁用 Go 模块下载运行 go list -m all 仅显示 akasha。现有依赖和可见源码未见 OpenAI DevKit。其 [Noncommercial License v1.0](https://github.com/openai/sign-in-with-chatgpt-devkit/blob/main/LICENSE) 与服务资格分开判断，不能标作 MIT。登录接入按[个人本地项目](https://developers.openai.com/cookbook/articles/sign-in-with-chatgpt)核对，仍需在实际分发前独立检查当时适用条件和主许可证。 |

## 1.3.1 如何处理同一批输入

在干净的 1.3.0 和 1.3.1 源码目录上运行同一份测试，使用内存模拟传输和 8 个合成 HTTP 200 响应。每个用例只有一次推理调用。对照表中的“通过”仅指从事件流获得完整合成文字。真正写入导图还须通过结构、版本和用户确认。

| 输入 | 1.3.0 结果 | 1.3.1 结果 |
|---|---|---|
| 标准 SSE，终态完整 | 通过 | 通过 |
| application/octet-stream，实际为完整 SSE | 统一提示 | 通过 |
| 无类型头，实际为完整 SSE | 统一提示 | 通过 |
| 普通 JSON，声称 completed | 统一提示 | non_stream，不采用 |
| HTML 页面 | 统一提示 | html，来源不明 |
| JSON 中明确的套餐用量限制码 | 统一提示 | usage_limit，暂停并提示官方用量入口 |
| text/plain，响应体为空 | 统一提示 | empty |
| SSE 在终态分隔空行之前截断 | 报流中断 | truncated，不使用片段 |

这 6 个相同旧提示演示了旧代码无法区分的情况。**它们不能还原那次线上响应。** 旧提示在基线 `plan.go` 第 249 行的类型检查触发。没有证据指向特定模型、图片页数、正文长度、代理、登录状态、套餐余额或实际扣费。新版没有针对该模型更改参数，也不尝试重现用户的原始材料。

### 同一响应只读一次

1. `account.go` 要求本次确认、所选账户和目录可见模型。确认后以同一访问令牌复查公开目录，使用模型 slug。`plan.go` 只向官方公开接口提交一次。禁用重定向，POST 不提供重放正文，401 和 429 均不自动重发。没有切换私有路径、计费账户、模型、网络设置或非流请求。
2. `plan_issue.go` 先区分目录和推理阶段、HTTP 状态、媒体类型与响应形状。对普通错误体最多读取 64 KiB 加一个边界字节。结构化错误可以在推理开始之前或 SSE 中出现。空响应、普通 JSON、无效 JSON、HTML、已知输入错误、认证、权限、413、407、502、504、速率和适用额度分别处理。若错误发生在取得 HTTP 响应前，可能只能显示传输失败或超时。
3. `plan_stream.go` 对同一 HTTP 200 响应兼容缺失或通用类型头，包括实际为 SSE 的 text/plain、application/octet-stream 和误标 JSON。只接受完整事件序列。严格拒收普通成功 JSON、冲突类型、声明为 HTML 的结果和不兼容的编码。该兼容处理属于本地读取策略，官方未承诺错误类型头。支持 BOM、单字节分片、三种换行、心跳和多行 data。事件顺序号若存在须递增。没有启用自动重连。
4. 单个事件限制 12 MiB，事件处理总读取上限 64 MiB，最后回答限制 4 MiB。只取 response.completed 中状态为 completed 的最终消息正文。拒绝、取消、失败、输出长度不足、缺少完整完成事件或最后正文均停止。临时片段、推理、工具输出和评论不能拼接为导图。过大或非标准响应可能被保守拒收。
5. `ui/app.js` 与本机服务分两步处理。首次确认决定是否发送。收到完整回答后校验七分支，展示题名、范围、条数与原句命中统计。再点「确认替换导图」才会覆盖当前整张导图，部分页也一样。放弃、校验失败与修订号冲突保留旧图。独立问答追加保存。停止等待不保证服务端停止处理。

### 如何读“本次诊断”

示例来自合成数据，`stage=responses HTTP 200 type=json result=non_stream shape=json` 表示请求进入了推理阶段，收到一个普通 JSON，缺少完成事件。`stage=models` 表示核对目录的阶段，无需把它当作已提交正文的证明。

- `limited` 仅表示 HTTP 429 限制类型不明。`rate` 是明确的速率限制。`usage_unknown` 表示服务暂不能核实用量。只有服务以已识别的错误码报告 `usage_limit` 时才作相应提示。不能凭它认定整周余额已用尽或推算重置时间。
- `html` 或 `gateway` 描述收到的内容或 HTTP 网关状态，无法据此断定具体网络配置。`truncated` 表示未取得完整终态。`non_stream` 不会触发 JSON 成功回退。
- 诊断不超过 180 个 ASCII 字符，错误码与参数只显示允许的字段。可选 ref 为响应标识 SHA-256 的前 12 个十六进制字符，仅用于本地对照。诊断不提供原始标识、账号、回调、凭据、请求正文、图像、原始错误消息或完整响应。没有自动上传诊断。无需分享个人日志或文件。

## 可复现的离线检查

基线 `Akasha-Source-1.3.0.zip` 的 SHA-256 为 `a8d65c67f07b57908cadd53bb46aad8a0151584841b4f78e0310bfca8aa1f96a`。修订前逐文件核对过 289 个源码与资源文件。解压 1.3.1 后进入 AkashaSource，使用已有 Go 1.24+ 工具链。可选的最后一行指向单独解压的原版源码，仅对自己信任的干净源码运行。

```sh
export GOWORK=off GOPROXY=off GOTOOLCHAIN=local
bash tests/replay.sh
go test -count=1 -buildvcs=false -run 'Test(Plan131|Regression131)' -v .
go test -race -count=1 -buildvcs=false ./...
go vet ./...
node tests/evidence.mjs
python3 licenses/verify-vendor.py
bash tests/replay.sh /path/to/1.3.0/AkashaSource
```

- **服务与请求**　Go 1.24.4 全量 40 个顶层测试和 99 个子测试通过，含竞态检查，未跳过。go vet 未报问题。15 组拆分与类型组合、51 组诊断、额外的超限和取消用例，均使用模拟传输。另用合成的 32 页文字与 8 张 JPEG 验证请求路径、模型选择、输入顺序、标志、隐私和提交次数。测试逐字节比较失败前后的原件与记录。有效结果需另行写入。测试没有模拟那篇论文的真实字节量、网络延迟或模型上下文上限。
- **本机界面**　Linux Chromium 158.0.8127.0 和 WebKit 26.5 各通过 9 组检查，另通过合成 PDF 检测。实际启动本机服务，账号和模型在浏览器访问本机 API 时拦截。单独的 Go 测试在上游传输层拦截，两个层次都没有访问线上模型。用 32 页合成 PDF 和 8 页配图检查预览、取消、非流、HTML、429、用量码、二次写入、放弃和旧修订冲突。测试详情见源码 `docs/Tests.md` 和 `tests/e2e.md`。
- **阅读能力**　保留本机导入和库、PDF 阅读、原文定位、笔记、七分支、逐步证明、跨论文关系、导图与导出。命中仅证明提取文字中存在对应片段，研究结论和推导需人工核查。没有新增 OCR 或自动核验文献真伪。`docs/Comparison.md` 是前一版的厂商资料对照，本次未实测竞品。

## 资格、依赖与手动途径

[官方接入范围](https://developers.openai.com/siwc/token-sharing-open-source)及[官方示例](https://developers.openai.com/cookbook/articles/sign-in-with-chatgpt)列出开源项目和个人本地项目。此候选版按个人本地项目保留可选接入。资格还取决于当时账号、权限、工作区、政策及模型，无法保证所有下载者可用。各安装首次主动登录生成自己的主机标识，客户端 ID 由官方签发。没有共享凭据。多人使用同一台电脑应分开 macOS 用户，切换 ChatGPT 账号不会隔离论文库。

本地服务沿用回环监听、来源与会话校验。授权记录采用钥匙串保护的密钥与加密文件，论文、笔记与备份为本机明文，备份不含授权库。程序不读取桌面会话。官方路径不可用时，选择「手动精读」，在自己已登录的 ChatGPT 桌面应用核对并发送材料，再回到本应用导入结果，检查后写入。Skydive 可按可复制的操作说明协助，未验证其实际连接。

未新增第三方运行时依赖。应用中的 22 份声明与相关资料来自源码，含 Go 的 BSD 类许可、PDF.js 的 Apache-2.0 与附属资源许可、KaTeX 的 MIT 与字体 OFL、Lucide 的 ISC 和部分 MIT。详见 `THIRD_PARTY_NOTICES.md`、`licenses/` 及 `ui/vendor/`。未发现打包 OpenAI DevKit，未为其更改许可。项目主许可证仍未选定。未公开仓库或上传 GitHub，发布前还须核对权限、品牌、依赖与最新接入条件。

## 构建及包一致性

- **本次构建**　在 Linux 用 `bash tools/cross/build.sh` 生成实体应用，使用 Go 1.24.4、Zig 0.14.1、Python 3 和 apple-codesign 0.29.0。编译 Objective-C 主程序时使用 `native/Interfaces.h` 和临时生成的框架链接声明。调用系统框架由 macOS 运行时提供。Go 后台嵌入 ui 和 sample。交叉编译器的目标是 macOS 13.0，应用最低系统声明为 13.3。链接与签名静态检查不验证 Apple SDK 接口、可启动性或本机钥匙串。
- **Mac 本机构建**　备份并退出旧版。在 AkashaSource 下，有 Apple 命令行工具及 Go 1.24+ 可运行 `bash native/build-mac.sh --universal`，只构建当前架构时省略选项。仅有 Swift 工具链可用 `bash Swift/build-mac.sh` 构建本地和手动备用版。两套 Mac 构建均未实测。请保留 Gatekeeper 保护。
- **核验交付物**　完整包包含 Akasha.app、源码、说明、App-SHA256.txt 和只读校验脚本。单独源码包没有应用。将原始两个 ZIP 与外部清单放在同一目录，另解压一份源码后，进入 AkashaSource，执行 `python3 tools/verify_release.py /path/to/downloads`。检查 ZIP 校验值、来源副本、应用逐文件摘要、两程序的 Mach-O 切片和可执行位。在 Mac 的完整包解压目录可另运行 `bash verify-mac.sh`。自建二进制可能因 SDK、链接器及签名而不同。随附摘要只检验一致性，不能认证发布者身份。
- **未测**　未在 macOS 设备启动或执行 Apple 系统验签，未测原生文件面板、钥匙串迁移、真实登录、在线模型、该次提交材料或 Skydive。仅 ad-hoc 临时签名，无 Developer ID 签名或 Apple 公证。没有证据可以宣布原线上问题已消除。
