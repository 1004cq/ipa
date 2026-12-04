# 部署指南

## 服务器准备

推荐 Ubuntu 22.04+ 或 Debian 12+，准备公网域名和 HTTPS。`BASE_URL` 必须使用 HTTPS，且 `/api/udid/callback` 可以被 Apple 设备访问。

## systemd 部署

```bash
sudo mkdir -p /opt/ipa/{certs,uploads,signed,plists,udids,logs,icons}
sudo cp certs/cert.p12 /opt/ipa/certs/
sudo cp certs/profile.mobileprovision /opt/ipa/certs/
sudo cp bin/ipa-server /opt/ipa/ipa-server
sudo cp -r static /opt/ipa/static
sudo cp .env.example /opt/ipa/.env
sudo chown -R www-data:www-data /opt/ipa
sudo chmod 600 /opt/ipa/.env /opt/ipa/certs/*
# 编辑 /opt/ipa/.env
sudo cp deploy/ipa.service /etc/systemd/system/ipa.service
sudo systemctl daemon-reload
sudo systemctl enable --now ipa
sudo journalctl -u ipa -f
```

宿主机需要先安装 zsign 并放入 PATH：

```bash
sudo apt update
sudo apt install -y git g++ pkg-config libssl-dev
sudo git clone https://github.com/zhlynn/zsign.git /tmp/zsign
cd /tmp/zsign/build/linux && sudo make && sudo cp zsign /usr/local/bin/
```

## Docker Compose

Dockerfile 会在构建阶段编译 zsign，并将前端 `static/` 一起复制到镜像，运行阶段只保留服务和 zsign。证书放在项目的 `certs/`，数据放在 `data/`：

```bash
mkdir -p certs data
cp .env.example .env
# 修改 .env，并把 cert.p12/profile.mobileprovision 放入 certs/
docker compose up -d --build
docker compose logs -f ipa
```

如果使用旧版 Docker Compose，可执行 `docker-compose`。不要把包含 p12 或密码的 `.env` 提交到 Git。

## Nginx

复制 `deploy/nginx.conf`，替换域名和证书路径。`client_max_body_size` 应与 `MAX_UPLOAD_SIZE` 一致或更大。Nginx 负责 HTTPS、静态 IPA/manifest 下载和反向代理；服务本身监听本机 8080。

## 清理任务

签名输入文件会在任务完成或失败后立即删除。任务状态持久化在 `/opt/ipa/jobs.json`，图标保存在 `/opt/ipa/icons/`。推荐从页面或认证 API 执行批量清理：

```bash
curl -X POST -H "Authorization: Bearer $AUTH_TOKEN" https://example.com/api/jobs/cleanup
```

该接口按 `RETENTION` 删除过期的成功/失败任务及其签名 IPA、manifest、日志和图标。仍可使用以下脚本作为按文件修改时间清理的运维兜底：

```bash
sudo cp scripts/cleanup.sh /usr/local/sbin/ipa-cleanup
sudo chmod +x /usr/local/sbin/ipa-cleanup
sudo crontab -e
# 每天 03:20 执行
20 3 * * * DATA_DIR=/opt/ipa RETENTION=24h /usr/local/sbin/ipa-cleanup >> /var/log/ipa-cleanup.log 2>&1
```

## 排查

- 任务失败：查看 API 返回的 `error`，并检查 `/opt/ipa/logs/<job-id>.log`。
- 超时：调整 `JOB_TIMEOUT`，同时确认 zsign、证书和 mobileprovision 路径可读。
- 无法安装：确认 manifest 和 IPA URL 使用 HTTPS，目标 UDID 已包含在描述文件中，且 Nginx 能返回 `application/octet-stream` 的 IPA。
- 上传失败：检查 `MAX_UPLOAD_SIZE`、Nginx 的 `client_max_body_size` 以及数据目录权限。

## 前端使用

打开服务首页后，可以在“签名安装”页面上传 IPA，在“UDID 管理”页面点击“开始获取 UDID”。页面会创建一个短期登记会话，下载描述文件后等待 Apple 回调；用户在 iPhone Safari 的“设置”中安装完成并返回页面后，页面会自动检查并显示本次设备信息。已收集设备会显示在 UDID 列表中。签名失败时，点击“查看详细日志”可以查看 zsign 输出。签名成功后页面会尝试发送浏览器通知；未授权通知时会使用页面内提示，不影响签名结果。

如果启用了 `AUTH_TOKEN`，点击页面右上角“设置”填写 Token。Token 只保存在当前浏览器的 localStorage，服务端不会把 Token 写入任务日志。设置弹窗也支持上传自己的 `.p12` 和 `.mobileprovision`，证书文件会保存到 `/opt/ipa/certs/current.*`，密码只保存在当前进程内；证书上传接口要求 `AUTH_TOKEN` 已启用。
