# 准备公开前还要做什么

当前交付是用于个人本地评估的候选版本。未向 GitHub 或其他公开仓库提交，也没有创建真实 OAuth 客户端、账号或者授权记录。项目作者尚未授予新的主许可证。将文件放在公开仓库并不能自动满足开源许可要求。

## 已准备

- 应用代码、Apple 工具链构建脚本、中文入门说明、模拟测试、教学样例、依赖来源与哈希、可读的测试结果和已知限制。没有用户的论文库、真实 PDF、登录文件、个人令牌、编译缓存或本机路径配置。
- 安装包不提供共享令牌、固定的用户主机标识、预签发客户端 ID 或 API Key。动态注册起始值是协议规定的公开参数。测试中只使用固定的虚构标识和运行时生成的临时模拟数据，不授权真实服务。
- `.gitignore` 排除常见的运行数据、个人文件和构建产物。`licenses/verify-vendor.py` 验证已列入清单的本地依赖文件。清单不能证明供应链或源代码没有缺陷。
- 两个程序均带本地临时签名。独立应用在 `Contents/Resources/Notices` 保留第三方许可。二进制文件仅进入完整安装包。

## 正式发布前由维护者核对

1. 在干净的 Mac 用户目录测试 Apple 芯片及 Intel，分别验证 SDK 编译、首次启动、从上一版保留笔记、文件选择与保存、退出进程、钥匙串和系统设置中的断开。不要将测试账户数据复制给其他人。
2. 若要公开使用套餐功能，先复核 [OpenAI 对开源工具与本机个人项目的说明](https://developers.openai.com/cookbook/articles/sign-in-with-chatgpt)、[交互要求](https://developers.openai.com/siwc/ui-ux-guidelines)、[预览限制](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations) 和当时适用的条款。公开分发、收费或托管时应按适用资格另行办理。不能预告所有套餐、地区和工作区都可用。
3. 经维护者授权后再单独进行官方真实登录验收。用两台机器或两个干净系统账号，分别检查新授权、切换工作区、权限撤销、续期、用量提示和退出。只用自行创作且获准发送的短测试材料，先验证取消。记录通过或失败即可，不保存回调 URL、令牌、邮件、私密原文或屏幕上的登录信息。本次未执行。
4. 确认项目名称、图标、样例内容和贡献者权利，选择与分发目的相容的主许可证。检查 [第三方声明](../THIRD_PARTY_NOTICES.md) 和上游保留要求。若之后引入 OpenAI DevKit，单独复核 Noncommercial License v1.0，保留完整原文、声明和第三方通知。不得把 DevKit 标为 MIT。当前实现未检测到该套件。
5. 只将 AkashaSource 的源文件作为仓库候选。复核待发布文件及 Git 历史，手工确认不含个人信息、账号、论文、日志、凭据、含私密信息的测试产物或凭据文件。真实数据应保存在仓库之外。若曾经泄露密钥，清理文件还不足够，需同时撤销。
6. 正式二进制分发应完成 Developer ID 签名、Apple 公证、干净机器下载与安装测试，核对发布哈希和发布者身份。参阅 [Apple 分发与公证说明](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)。当前文件未满足这些发布验收项。保留 Gatekeeper 保护。

