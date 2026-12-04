# ipa

Self-hosted iOS IPA signing service built with Go.

使用 zsign 进行签名，支持 Ad Hoc 证书（需要 UDID）和 OTA 安装。

## 功能

- 用户上传 IPA 进行签名
- 自动生成 itms-services 安装链接
- UDID 收集支持（适合个人开发者证书）
- 基础的管理功能

## 快速开始

详见 [docs/PROJECT.md](docs/PROJECT.md) 和 [docs/FEATURES.md](docs/FEATURES.md)。

## 技术栈

- Go
- zsign (external)
- Nginx + HTTPS
