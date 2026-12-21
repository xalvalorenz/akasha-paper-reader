# 虚空终端 1.4.2 的组件来源和许可

核对日期 2026-12-21。本清单记录源码和 Mac 分发包使用的第三方材料。项目自身代码采用 MIT 许可证，详见根目录 LICENSE。各组件的许可仅适用于相应的材料。

1.4.2 沿用同一组依赖和许可。行内排版与证据表导出复用本地 KaTeX、样式及字体，本轮复核了本地依赖文件摘要，未重新下载上游归档。下列组件来源和版本记录沿用 1.4.1 的审查。

1.4.1 的凭据访问调整、排版、引文索引和关系图使用已有 Go 标准库、浏览器功能、本地 PDF.js 与 KaTeX。没有加入第三方 OCR、外部检索服务或模型权重。公开论文只用作包外验证输入，测试脚本仅保留版本、摘要、公式检查和定位所需的短标记。未新增运行时依赖。tools/cross 下的 Linux 打包辅助脚本使用 Python 标准库与下列本地构建工具。测试使用独立的 Playwright 环境和 Node.js，二者均未内嵌。

## 如何复核

在解压后的 AkashaSource 目录运行以下命令。第一行无需联网，第二行使用 Go 工具链，第三行列出 Go 按目标平台纳入的内部依赖。

```sh
python3 licenses/verify-vendor.py
GOWORK=off GOPROXY=off go list -m all
for cpu in arm64 amd64; do GOWORK=off GOPROXY=off CGO_ENABLED=0 GOOS=darwin GOARCH="$cpu" go list -buildvcs=false -deps . | grep '^vendor/' | sort; done
```

[来源及包摘要](licenses/sources.json) 记录 5 个上游压缩包及其 SHA-512 或 SHA-256。[文件摘要](licenses/vendor-sha256.txt) 记录分发的前端资源、图标源码、Go 和 core-js 许可证及来源清单。摘要可发现文件变动，无法证明作者身份。可另行按来源清单下载原包，保持原文件名并置于同一目录，用 `python3 licenses/verify-vendor.py /path/to/archives` 复核原包及直接复制的文件。脚本不执行归档内容。加工过的图标、OFL 说明和本项目的 NOTICE 文件只做本地摘要校验。

## 随软件分发的内容

| 软件或材料 | 本次核对 | 权利声明与许可 |
| --- | --- | --- |
| [Go](https://go.dev/LICENSE) | 主版后台交叉编译工具链为 go1.24.4。go.mod 的 go 1.24 是语言版本。未添加外部 Go 模块。两种 Mac 架构的标准库会使用 Go 内置的 golang.org/x/crypto v0.30.0、x/net v0.32.1-0.20250304185419-76f9bf3279ef、x/text v0.21.0，amd64 还使用 x/sys v0.28.0 | 与上述四份工具链内置许可逐字节一致的 [Go-LICENSE](Go-LICENSE)，BSD 三条款 |
| [Mozilla PDF.js](https://mozilla.github.io/pdf.js/getting_started/) | pdfjs-dist 6.5.438，构建号 0a4153349。取 legacy/build 两个压缩 ES 模块和本地资源子集。未携带 PDF 脚本沙箱 | [Apache-2.0](ui/vendor/pdfjs/LICENSE) 和[本项目的变更说明](ui/vendor/pdfjs/NOTICE.txt)。附属资源另有许可，见下表 |
| [core-js](https://github.com/zloirock/core-js/blob/v3.51.0/LICENSE) | 两个 PDF.js 模块均含 3.51.0 版本与版权标记，补入该版本 npm 包的许可原文 | [MIT](licenses/core-js-LICENSE.txt) |
| [KaTeX](https://github.com/KaTeX/KaTeX) | katex 0.16.33 的 CSS、JS 及 20 个 WOFF2 直接取自 dist。只使用本地 WOFF2 | 代码沿用 [MIT](ui/vendor/katex/LICENSE)。逐个检查字体 name 表，字体另遵循 [SIL OFL 1.1](ui/vendor/katex/OFL.txt)，含保留字体名。正文依据 [OFL 官方版本](https://openfontlicense.org/open-font-license-official-text/) |
| [Lucide](https://lucide.dev/license) | lucide-static 0.544.0。提取 193 个 SVG 的内部元素组成 ui/icons.js。逐个比对原图移除注释和 svg 外层标签后的内容 | [ISC 及 Feather 部分 MIT](ui/vendor/lucide-LICENSE)。按实际版本保留两段文本 |

## PDF.js 的附属资源

| 目录 | 逐项识别 |
| --- | --- |
| [cmaps](ui/vendor/pdfjs/cmaps/LICENSE) | 168 个 Adobe 二进制字符映射和 Adobe 三条款许可，用于处理字符编码 |
| [iccs](ui/vendor/pdfjs/iccs/LICENSE) | CGATS001Compat-v2-micro.icc 色彩配置，CC0 1.0 |
| [standard_fonts](ui/vendor/pdfjs/standard_fonts/LICENSE_FOXIT) | 10 个 Foxit PFB 字体，PDFium 三条款许可 |
| [Liberation Sans](ui/vendor/pdfjs/standard_fonts/LICENSE_LIBERATION) | 4 个 TTF 来自 [上游 2.1.5](https://github.com/liberationfonts/liberation-fonts/releases)，SIL OFL 1.1。直接使用发布包的原始字体及许可 |
| [wasm](ui/vendor/pdfjs/wasm/) | JBIG2、OpenJPEG 和 qcms 对应的二进制或回退脚本。保留全部 8 份 LICENSE_*，包括 PDFium BSD 类条款、Apache-2.0、BSD 二条款和 MIT。目录也保留 QuickJS 声明，未单独打包 QuickJS 解释器 |

1.2.0 随 pdfjs-dist 提供的 4 个 Liberation Sans 1.07.4 文件采用 GPLv2 加字体例外。1.3.0 更换了这组 TTF 和配套许可。两份 PDF.js 核心模块未改。未嵌入字体的 PDF 在不同设备上可能出现替代字体和字形度量变化，排版敏感的页面应回到原件复核。版本替换只涉及阅读器的字体资源，用户文档不随之改变。

## 登录实现、开发工具与发布前的界限

- 已查阅 [Sign in with ChatGPT](https://developers.openai.com/siwc/token-sharing-open-source/sign-in) 和 [DevKit 目录](https://github.com/openai/sign-in-with-chatgpt-devkit)。本项目用 Go 标准库实现协议，前端使用原生 JavaScript。在可见源码、模块依赖与前端分发文件中，未发现 @siwc/local、@siwc/react、Paste Perfect 或 DevKit 设计资产。接口兼容性不代表 SDK 依赖。未对所有历史片段做抄录鉴定。
- [OpenAI Sign in with ChatGPT DevKit 许可证](https://github.com/openai/sign-in-with-chatgpt-devkit/blob/main/LICENSE) 为 Noncommercial License v1.0。将来如果加入其代码或素材，先确认目的与分发符合许可，随附完整原文、相应声明和更改标识，并按第 4 节要求以相同许可提供适用修改，商业用途按其条款取得另行许可。不得把这些材料改标为 MIT。第 5 节还明确区分品牌资产许可与服务访问。
- [OpenAI 接入范围](https://developers.openai.com/cookbook/articles/sign-in-with-chatgpt) 与软件许可分别核对。当前按个人本地用途准备。公开给他人用之前须确定本项目许可证、其他贡献者权利和当时适用的接入条件，尤其在收费或远程托管场景。仅有源码下载地址不足以确立开源资格。
- macOS 通过系统提供的 AppKit、Foundation、WebKit、Security、CoreFoundation 和系统运行库工作。Swift 备用版还用 CryptoKit。未随包提供 Apple SDK 或系统框架。[Apple 开发工具条款](https://developer.apple.com/support/terms/) 及系统要求仍适用。native/Interfaces.h 包含跨平台编译用的声明。随附图标 native/Akasha.icns 和 ui/mark.svg 来自本项目旧版，公开前需确认品牌、素材及权属。
- [Zig 0.14.1](https://ziglang.org/download/) 用于构建主程序，[apple-codesign 0.29.0](https://github.com/indygreg/apple-platform-rs) 用于临时签名。未捆绑编译器、签名工具或浏览器测试环境。源码本地构建由 Apple 工具链完成。该列表没有对工具链所有生成代码和上游 WebAssembly 内部逐函数追溯。内容审核不能代替发布前的依赖安全更新、真机验证和许可复核。
- 向他人提供二进制时请一同提供本说明、Go-LICENSE、licenses 和 ui/vendor 内各许可及通知。正式发布前将这些声明纳入打包验证。请检查提交的完整文件列表、历史与示例权属，排除私人论文、账号、凭据、日志及备份。.gitignore 仅防止常见未跟踪文件误入，不能清理已提交内容。
