# 功能清单

## 核心功能

- [ ] 用户上传 IPA 文件
- [ ] 调用 zsign 使用固定 p12 + mobileprovision 进行签名
- [ ] 自动生成 manifest.plist
- [ ] 返回 itms-services:// 安装链接
- [ ] 二维码生成（可选）

## UDID 相关（Ad Hoc 必需）

- [ ] 生成 .mobileconfig 描述文件
- [ ] 接收 iOS 上报的 UDID
- [ ] 保存并展示已收集的 UDID 列表
- [ ] 提示管理员更新描述文件

## 管理功能

- [ ] 查看已签名任务列表
- [ ] 手动清理过期文件
- [ ] 证书和描述文件配置

## 安全与稳定

- [ ] HTTPS 必须
- [ ] 上传大小限制
- [ ] 基本的请求限流
- [ ] 定时清理临时文件

## 未来功能

- [ ] 自动解析 IPA 元数据
- [ ] 多证书支持
- [ ] 用户登录 / Token 认证
- [ ] App Store Connect API 自动生成描述文件
