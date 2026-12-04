# ipa

Self-hosted iOS IPA signing service built with Go + zsign.

专为付费个人开发者证书（Ad Hoc）设计，支持 UDID 收集、IPA 重签名与 OTA 安装。

## 快速链接

- [项目方案与架构](docs/PROJECT.md)
- [功能清单](docs/FEATURES.md)

## 核心流程

1. 用户获取 UDID（安装 .mobileconfig）
2. 管理员将 UDID 加入描述文件
3. 用户上传 IPA
4. 服务端使用 zsign + 你的 p12 进行签名
5. 返回 itms-services 安装链接

## 技术栈

- **语言**: Go
- **签名**: zsign
- **Web**: Gin
- **部署**: Nginx + HTTPS + systemd
