# ipa

Self-hosted iOS IPA signing service built with **Go + zsign**.

专为付费个人开发者证书（Ad Hoc）设计，支持 UDID 收集、IPA 重签名与 OTA 安装。

## 特点

- 单二进制部署，资源占用低
- 支持 UDID 收集
- 一键生成 itms-services 安装链接
- Docker 支持
- 完整部署脚本

## 快速开始

```bash
# 克隆后
cp .env.example .env
# 编辑 .env 填写 P12 密码和域名

# 编译
make build

# 运行
./bin/ipa-server
```

详细部署请看 [docs/DEPLOY.md](docs/DEPLOY.md)。

## 文档

- [项目方案与架构](docs/PROJECT.md)
- [功能清单](docs/FEATURES.md)
- [证书管理](docs/CERT_MANAGEMENT.md)
- [部署指南](docs/DEPLOY.md)
