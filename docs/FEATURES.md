# 功能清单

## 已完成

- IPA 上传大小、扩展名和 ZIP 结构校验。
- 自动读取 XML/binary `Info.plist`，提取 Bundle ID、版本号和应用名称。
- 使用真实元数据生成 OTA manifest 和安装链接。
- 异步任务队列、并发 worker、任务超时、任务列表、状态查询。
- zsign stdout/stderr 持久化到 `logs/<job-id>.log`。
- 任务完成/失败后的上传临时文件清理。
- 符合 Apple Profile Service 格式的 mobileconfig。
- 解析 iOS XML/binary plist 回调，保存和查看 UDID。
- 通过 Nginx、IP 白名单或 VPN 提供公网访问控制。
- Docker、Compose、systemd、Nginx 和 cron 清理部署。
- 移动端签名进度和 UDID 管理页面。

## 当前边界

- 任务状态保存在内存，服务重启后历史任务不可查询；文件保留在磁盘直到清理脚本处理。
- UDID 收集后不会自动调用 App Store Connect API 更新设备和描述文件。
- 证书只支持通过配置文件指定的单个 p12 和 mobileprovision。
- HTTPS、限流和公网访问控制建议由 Nginx 或云负载均衡提供。
