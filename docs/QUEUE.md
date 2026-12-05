# 任务队列

服务使用内存队列异步执行 zsign，默认 2 个 worker，队列容量 100。上传接口只负责保存和解析 IPA，然后返回任务 ID；签名过程不会阻塞上传请求。

任务状态为 `pending`、`running`、`success` 或 `failed`。每个任务有创建、开始和结束时间，以及应用名称、Bundle ID、版本号。`JOB_TIMEOUT` 控制 zsign 最长运行时间，超时会终止子进程并保留日志。

```text
POST /api/sign       multipart 字段 ipa
GET  /api/job/:id    查询一个任务
GET  /api/jobs       查询当前进程的全部任务
GET  /api/job/:id/log 查询 zsign 日志（最多 1 MiB）
```

失败任务的详细 zsign 输出位于 `DATA_DIR/logs/<job-id>.log`。输入上传文件在任务结束后删除；成功生成的 IPA 和 manifest 按清理脚本的保留周期处理。

由于队列是内存实现，服务重启后任务列表会清空。需要跨重启恢复、重试或多实例部署时，再接入 Redis/数据库任务存储。

前端的“任务列表”页面会展示任务状态；失败任务可以直接点击“查看日志”。日志接口只返回 zsign 的标准输出和错误输出，不会公开证书密码等配置内容。公网部署时应由 Nginx 或 VPN 提供访问控制。
