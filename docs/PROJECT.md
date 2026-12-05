# 项目方案与架构

## 1. 项目目标

搭建一个完全自控的 iOS IPA 签名服务：

- 管理员上传并固定自己的 **p12 证书** 和 **.mobileprovision 描述文件**
- 用户只需上传 IPA
- 后台自动调用 **zsign** 进行重签名
- 生成 `manifest.plist` 并返回 `itms-services://` 安装链接
- 支持 **Ad Hoc**（个人付费开发者证书，必须收集 UDID）

## 2. 整体架构

```
┌──────────────┐      ┌──────────────────┐      ┌─────────────────┐
│   用户浏览器    │      │   Go 后端服务       │      │   文件存储          │
│  (Safari)     │─────▶│  - 上传接口         │─────▶│  uploads/        │
│               │      │  - UDID 收集        │      │  signed/         │
│               │◀─────│  - 调用 zsign        │      │  plists/         │
│               │      │  - 生成 plist        │      │  certs/          │
└──────────────┘      │  - 返回安装链接      │      │  udids/          │
                        └──────────────────┘      └─────────────────┘
                                 │
                                 ▼
                        ┌──────────────────┐
                        │     zsign         │
                        │  (CLI 签名工具)     │
                        └──────────────────┘
```

## 3. 技术选择

| 组件       | 选择          | 理由 |
|------------|---------------|------|
| 语言       | **Go**        | 单二进制部署、内存占用低、部署干净 |
| Web 框架   | Gin           | 简单高效，适合文件上传 |
| 签名引擎   | **zsign**     | Linux 可直接运行，无需 Mac |
| 存储       | 本地文件系统  | 初期简单，后续可加 SQLite |
| 反代       | Nginx         | HTTPS、静态文件、限制上传大小 |
| 证书       | Let's Encrypt | 必须 HTTPS |

## 4. 目录结构

```
/opt/ipa/
├── certs/
│   ├── cert.p12
│   └── profile.mobileprovision
├── uploads/          # 临时上传
├── signed/           # 签名后的 IPA
├── plists/           # manifest.plist
├── udids/            # 收集到的 UDID
├── logs/
└── ipa-server        # 编译后的二进制
```

## 5. 核心流程

### 5.1 UDID 收集

1. 用户访问 `/udid`
2. 服务端生成 `.mobileconfig`
3. 用户在 Safari 中安装描述文件
4. iOS 向回调地址 POST UDID
5. 后端保存 UDID 并跳转显示

### 5.2 IPA 签名

1. 用户上传 IPA
2. 后端保存到 `uploads/`
3. 调用 zsign：
   ```bash
   zsign -k certs/cert.p12 -p $PASSWORD -m certs/profile.mobileprovision -o signed/xxx.ipa -f uploads/xxx.ipa
   ```
4. 生成 `manifest.plist`
5. 返回安装链接

### 5.3 OTA 安装

```
itms-services://?action=download-manifest&url=https://your-domain.com/plists/xxx.plist
```

## 6. 部署要求

- Ubuntu 22.04+ / Debian 12+
- 已安装 zsign
- Nginx + HTTPS
- 域名解析到服务器
- 足够磁盘空间（签名临时文件会占用）

## 7. 安全注意事项

- p12 密码使用环境变量
- 限制上传大小（建议 500MB）
- 定时清理过期文件
- 不要把 certs 目录对外暴露
- 公网部署时建议由 Nginx 配置 Basic Auth 或 IP 白名单，也可以仅通过 VPN 访问

## 8. 后续进化方向

- 自动解析 IPA 的 Bundle ID、版本、图标
- 支持修改 Bundle ID
- App Store Connect API 自动更新描述文件
- 多证书管理
- 任务队列与异步签名
