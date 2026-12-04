# 项目方案

## 目标

自建一个 Web 服务：
- 管理员提供 p12 证书和 mobileprovision
- 用户上传 IPA
- 后台使用 zsign 重签名
- 返回 itms-services OTA 安装链接

适合付费个人开发者证书（Ad Hoc，需要 UDID）。

## 架构

```
用户浏览器
   ↓ 上传 IPA / 获取 UDID
Go 后端 (Gin 或 标准 net/http)
   ↓ 调用 zsign
签名后 IPA + manifest.plist
   ↓ HTTPS
iPhone Safari 安装
```

## 技术选择

- **语言**: Go（单二进制部署、资源占用低、部署干净）
- **签名引擎**: zsign
- **Web 框架**: Gin 或 标准库
- **存储**: 本地文件系统（初期），可后续加 SQLite

## 目录结构建议

```
/opt/ipa/
├── certs/          # p12 + mobileprovision
├── uploads/
├── signed/
├── plists/
├── udids/
└── server         # 编译后的二进制
```

## 部署

- Ubuntu/Debian VPS
- 安装 zsign
- Nginx 反代 + HTTPS (Let's Encrypt)
- systemd 管理服务

## 后续优化

- 自动解析 IPA 的 Bundle ID / 版本
- App Store Connect API 自动更新描述文件
- 用户认证与限流
