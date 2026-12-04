# IPA 签名服务

基于 Go、Gin 和 [zsign](https://github.com/zhlynn/zsign) 的自建 iOS IPA 重签名服务。服务适合 Ad Hoc 场景：使用固定的 p12 与 `.mobileprovision` 签名，设备 UDID 必须已经包含在描述文件中。

## 已实现功能

- IPA 上传大小限制，上传后读取 `Payload/*.app/Info.plist`，提取 Bundle ID、版本号和应用名称。
- 任务队列支持并发 worker、状态轮询、任务列表、超时控制、zsign 错误日志，并将任务记录持久化到 `DATA_DIR/jobs.json`；服务重启后会恢复成功/失败记录，重启前未完成的任务会明确标记为失败。
- 上传后尝试解析 IPA 内置 PNG/JPEG 应用图标，保存到 `DATA_DIR/icons/` 并在任务列表和当前任务中展示。
- 支持按 `RETENTION` 批量清理过期终态任务及其 IPA、签名包、manifest、日志和图标文件。
- 根据真实应用信息生成 OTA `manifest.plist`，返回 `itms-services://` 安装链接。
- 生成合法的 UDID 收集 `.mobileconfig`，解析 iOS XML/binary plist 回调并保存到 `udids/udids.json`。
- Vue 3 CDN 单页前端，包含分阶段进度、移动端/桌面端适配、任务列表、失败日志查看、错误操作引导和 UDID 管理页面。
- 签名成功后可发送浏览器通知；用户未授权通知时自动降级为页面内 toast 提示。
- 前端支持浅色/深色主题和中文/English 切换，偏好保存在当前浏览器的 `localStorage` 中，无需改动后端配置。
- 支持在“访问设置”中上传自己的 `.p12` 与 `.mobileprovision`，填写 p12 密码后启用为后续新任务的签名凭据。
- 可选 API Token、Docker/Compose、systemd 和 Nginx 部署配置。

## 本地运行

```bash
cp .env.example .env
# 修改 BASE_URL、P12_PATH、PROV_PATH 和 P12_PASSWORD
make build
./bin/ipa-server
```

运行环境需要能执行 `zsign`。默认数据目录为 `/opt/ipa`，服务会自动创建 `uploads/`、`signed/`、`plists/`、`udids/`、`logs/` 和 `icons/`。

## API

`POST /api/sign` 使用 multipart 字段 `ipa` 上传 IPA，返回 `jobId`。随后轮询 `GET /api/job/:id`，状态为 `success` 时读取 `installUrl`。`GET /api/jobs` 返回持久化的任务记录；`GET /api/job/:id/log` 返回该任务的 zsign 日志，最多返回 1 MiB。失败任务可通过该接口定位证书、描述文件或 zsign 参数问题。认证开启时，`POST /api/jobs/cleanup` 会清理超过 `RETENTION` 的成功/失败任务及关联文件，并返回 `removed` 数量。

UDID 页面会先创建一次性登记会话：`GET /api/udid/session` 返回 `sessionId` 和带会话参数的 `configUrl`；前端打开该地址下载描述文件，iPhone/iPad Safari 安装后，Apple 会回调 `POST /api/udid/callback?session=<sessionId>`。页面会自动轮询 `GET /api/udid/session/:id`，收到回调后直接显示本次设备信息，不再要求用户手动刷新。已保存设备通过受保护的 `GET /api/udids` 查看。UDID 配置下载和回调不能要求用户 Token，否则 iOS 无法提交；签名和管理接口可以通过 `AUTH_TOKEN` 保护。登记会话默认 10 分钟过期。

启用 `AUTH_TOKEN` 后，已认证用户可以通过 `POST /api/certificate` 上传 multipart 字段 `p12`、`mobileprovision` 和 `password`，或直接在前端右上角“设置”中上传。证书文件保存为 `DATA_DIR/certs/current.p12` 和 `current.mobileprovision`，密码只保存在当前进程内，不会写入 API 响应或任务日志。正在排队的任务会锁定提交时的证书配置；上传新证书只影响后续任务。服务重启后建议继续通过环境变量提供 `P12_PASSWORD`，或重新在前端上传证书。

启用认证后，使用以下任一请求头：

```text
Authorization: Bearer <AUTH_TOKEN>
X-API-Token: <AUTH_TOKEN>
```

## 配置

| 环境变量 | 默认值 | 说明 |
| --- | --- | --- |
| `BASE_URL` | `https://your-domain.com` | 必须是公网 HTTPS 地址，供 OTA 和 Apple 回调使用 |
| `MAX_UPLOAD_SIZE` | `524288000` | 最大 IPA 字节数，默认 500 MiB |
| `JOB_TIMEOUT` | `20m` | 单个 zsign 任务超时 |
| `RETENTION` | `24h` | 任务批量清理和文件清理的保留时间 |
| `WORKERS` | `2` | 并发签名 worker 数 |
| `AUTH_TOKEN` | 空 | 空值关闭 Token 认证 |

## 测试和检查

```bash
go test ./...
go vet ./...
```

移动端打开页面后，可在顶部切换主题和语言；主题会跟随系统深色偏好初始化，手动选择后以浏览器中的设置为准。语言切换只影响界面文案，不会改变 IPA、Bundle ID、UDID 或任务日志中的原始数据。

测试覆盖 XML plist、IPA 元数据、图标提取、manifest、任务持久化和过期清理。生产环境建议通过 Nginx 提供 HTTPS，并限制 `/api/` 的请求速率。浏览器通知需要用户在页面首次请求时允许权限；拒绝权限不影响签名，页面 toast 仍会提示结果。

## 重要限制

Ad Hoc 安装要求目标设备 UDID 已加入 Apple Developer 后台并重新生成描述文件。服务收集到 UDID 后不会自动调用 Apple Developer API，管理员仍需更新并替换 `PROV_PATH` 指向的描述文件。任务记录会写入 `jobs.json`，但服务重启不会继续执行中断的签名任务；这些任务会恢复为失败状态，需重新上传。自动清理接口只处理已记录且超过保留期的终态任务；`scripts/cleanup.sh` 仍可作为按文件时间清理的运维兜底。

部署步骤见 [docs/DEPLOY.md](docs/DEPLOY.md)，证书说明见 [docs/CERT_MANAGEMENT.md](docs/CERT_MANAGEMENT.md)。
