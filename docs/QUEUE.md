# 任务队列系统

## 概述

使用内存任务队列实现异步 IPA 签名，避免长时间签名阻塞 HTTP 请求。

## 特点

- 默认 2 个并发 worker
- 提交任务后立即返回 Job ID
- 支持状态轮询（pending / running / success / failed）
- 签名完成后自动生成安装链接
- 前端自动轮询状态

## API

### 提交签名任务
```
POST /api/sign
Content-Type: multipart/form-data

返回：
{
  "success": true,
  "jobId": "xxx",
  "status": "pending"
}
```

### 查询任务状态
```
GET /api/job/:id

返回：
{
  "id": "xxx",
  "status": "success",
  "installUrl": "itms-services://..."
}
```

## 扩展建议

- 增加 Redis 持久化（使用 asynq）
- 支持任务优先级
- 增加任务超时与重试
- 持久化任务历史
