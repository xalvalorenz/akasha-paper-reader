# 1.4.1 本机服务、原生窗口与隐私核对

1.4.2 沿用本版的本机服务和主程序逻辑。新证据表 HTML 复用本机样式、字体与导出路径。它含选中条目和摘录，分享前请先检查文件。[本轮验收](Verification142.md)单列新版改动和未测项。

本次核对的对象是完整版的 Go 服务、AppKit 主程序和备用 Swift 源码。桌面窗口使用打包的前端资源，Go 只对本机回环地址提供阅读界面和本机 API。它和浏览器中打开的 ChatGPT 是独立会话。

## 访问边界

| 范围 | 1.4.1 的实现 | 检查依据 |
| --- | --- | --- |
| 回环监听 | 只绑定 127.0.0.1 的临时端口。阅读服务与登录回调各自监听，分别验证请求。 | `main.go`、`siwc_oauth.go` |
| 本机 API | 需要精确的 Host、唯一且匹配的 Origin、新启动时生成的 32 字节随机值、POST /api 和 JSON 内容类型。拒绝重复凭据头、跨站标记和查询串。没有跨域授权响应。 | `apiHeaders`、`TestLoopbackBrowserBoundary` |
| 界面资源 | 未认证的本机进程仅能读取打包的公开 UI 文件。禁止目录列表、子框架、表单提交和向其他来源发起页面网络连接。应用进程仍可按用户要求执行官方授权、模型目录和推理请求。 | `Hub.handler` 和响应头 |
| 原生桥 | 只有阅读器主文档可调用打开文件、弹出保存面板、尝试打开安装的 ChatGPT、退出。新窗口和子框架导航不获准。仅在用户点击受支持的官方用量或下载链接时交给系统浏览器。 | `native/main.m`，未真机测试 |
| 保存 | 用户在系统保存面板选择位置。限制建议文件名和扩展名，禁止隐藏文件、路径、双向覆盖字符与更改扩展名。取消面板不执行写入。 | `exportName`、`NSSavePanel`，未真机测试 |
| 钥匙串 | 启动仅建立管道事件监听。原生进程只处理显式账号操作发出的固定读取或创建指令。无定时钥匙串探测，失败后不自动重试。密钥仅通过与辅助进程的匿名管道传递。网页不能指定钥匙串项目或读取密钥。钥匙串访问失败时不保存明文凭据。 | `localVaultKey`、`readVaultRequest`、`keyvault.go`，未真机测钥匙串 |
| 文件与备份 | 启动时检查应用目录和 Papers 目录的类型、所有者及其他用户写权限。打开记录和原件时拒绝末级符号链接。备份仅写入允许的论文记录、原件和已知偏好字段，排除独立凭据库与未知旧配置字段。 | `localDirectory`、`openRegular`、`writeBackup`、`main_test.go` |

静态资源和接口统一使用 `no-store`。启动时，临时访问值通过本机进程管道传给窗口的 URL 片段，界面取出后替换当前地址。WebKit 使用非持久数据存储。开发时直接运行 Go 服务会在标准输出打印本机入口地址，不能分享该地址或日志。测试时只将 `AKASHA_HOME` 指向自己控制的临时目录。

授权回调必须能接收系统浏览器的重定向。它不使用阅读 API 的自定义请求头，而是单独校验本机端口、固定路径、一次性状态及授权响应。页面上的发送确认由应用前端执行。Go 服务要求每次推理请求携带确认标志，该标志自身不能证明操作者意图。

## 使用限制

- 本机论文、笔记、问答、导出和备份含明文内容。请勿将真实资料放入应用源码、演示样例、测试目录、公开仓库或问题报告。复制文字到剪贴板后由操作系统及其他获准应用管理。
- 一套 macOS 用户目录对应一份默认资料库。切换 ChatGPT 账号不会分隔本机论文。多人使用同一台 Mac 时应分别使用自己的 macOS 登录账户。不要转移或共享授权库。
- 本地端口限制和会话检查不能防御同一系统用户下已受控的应用、系统管理员或遭替换的应用程序。当前包使用临时签名，未进行 Apple 开发者签名、公证或独立安全审计。若 macOS 阻止运行，请保留系统安全保护。
- “打开 ChatGPT”按本机安装路径、应用名称和标识匹配候选程序，不传论文、指令、授权材料或账号状态。应用名称和标识也不提供发布者身份保证。请在熟悉的官方客户端中核对后再粘贴。
- 原生导出使用内存缓冲区和 Base64，大型整库备份仍受可用内存限制。保存前检查目的位置，避免覆盖同名文件。迁移个人资料前先备份。

## 可重复检查

使用 Go 1.24 或更高版本，在源码根目录执行以下命令。回环测试用临时库和自编样例，不使用真实账号或论文。

```sh
GOTOOLCHAIN=local GOPROXY=off go test -count=1 -v -run 'TestHub|TestLoopbackBrowserBoundary|TestLocalDirectoryBoundary|TestBackup|TestLibrarySymlink' ./...
```

`TestLoopbackBrowserBoundary` 使用临时回环 TCP 监听器验证 22 种浏览器请求，包括合法访问、错误和重复请求头、跨站、旧浏览器不发 Fetch Metadata、路径别名、预检及敏感文件路径。没有 IPv4 回环支持时该测试会标为跳过，请检查运行记录。

本轮在 Linux 上执行了上述测试、竞态检查和主程序两种架构的交叉编译。Swift 备用版仅复查构建脚本的 Shell 语法。未执行 Mac 原生窗口导航、文件面板、钥匙串、退出回写、签名验证或真实账户登录。发行前应在干净的 macOS 测试用户下检查这些交互，并在两种架构上使用合成样例完成一次导入、重启和导出。

## 官方参考

- [OpenAI 注册与登录](https://developers.openai.com/siwc/token-sharing-open-source/sign-in)
- Apple WebKit 的 [导航目标](https://developer.apple.com/documentation/webkit/wknavigationaction/targetframe)、[主框架](https://developer.apple.com/documentation/webkit/wkframeinfo/ismainframe) 和 [非持久数据存储](https://developer.apple.com/documentation/webkit/wkwebsitedatastore/nonpersistent%28%29)
- [Apple 钥匙串服务](https://developer.apple.com/documentation/security/keychain-services)
- [Apple 分发前的公证说明](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)

这些来源说明系统接口和协议。项目实现及实测范围以上表和本地测试为准。

## 在 Mac 上从源码构建

先安装含 macOS SDK 的 Apple 命令行工具或 Xcode，以及 Go 1.24 或更高版本。进入源码根目录，按需求选择其一。

- `bash native/build-mac.sh` 运行 Go 测试，按当前终端架构编译桌面程序和后台。
- `bash native/build-mac.sh --universal` 分别构建 arm64 与 x86_64，再分别为桌面程序和后台合并架构。需要当前 Apple SDK 支持两个目标。参考 [Apple 双架构构建说明](https://developer.apple.com/documentation/apple-silicon/building-a-universal-macos-binary)。
- `bash Swift/build-mac.sh` 构建备用的本地阅读和手动收发版，不使用 Go，详见 Swift 目录下的本机构建说明。

两种完整版构建都先检查目标架构，然后对新生成的后台和应用依次做本地临时签名并请求系统验签。输出目录每次新建，脚本不会替换安装中的应用。只有全部步骤完成时才显示成功信息。构建脚本不启动真实账号授权。Apple 工具链的输出与本次 Linux 交叉编译的二进制可能存在差异，不应以 ZIP 的哈希判断自主构建是否成功。以上 Mac 构建流程尚待实机验证。
