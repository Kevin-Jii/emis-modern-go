<!--
文件名称：notification-center.md
功能说明：记录通知中心相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 消息中心与护士排班

## 通知方案

消息中心采用 REST + SSE 的组合，不使用 SSE 承担列表查询和已读写入。

- REST 负责通知列表、未读统计、单条已读和全部已读，状态持久化到 MySQL。
- SSE 只发送 `notification-summary` 更新信号，navbar 收到后刷新未读计数和当前列表。
- 浏览器断线会自动重连，同时保留 60 秒普通接口轮询作为降级路径。
- 未读状态不依赖浏览器内存，用户换设备或重新登录后仍保持一致。

当前接口：

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/v1/notifications` | 查询未读或全部通知，可按类型筛选 |
| GET | `/api/v1/notifications/stream` | 建立 SSE 更新通道 |
| PUT | `/api/v1/notifications/{notificationId}/read` | 标记单条已读 |
| PUT | `/api/v1/notifications/read-all` | 标记全部已读 |

消息维护接口使用项目权限模块 `NOTIFICATION_MANAGEMENT`，项目管理员默认拥有权限，其他角色按查询、新增、修改、删除权限位授权：

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/v1/projects/{projectId}/notifications` | 分页查询项目消息，可按接收人、类型、级别、状态和关键词筛选 |
| POST | `/api/v1/projects/{projectId}/notifications` | 创建消息并实时通知接收人 |
| GET | `/api/v1/projects/{projectId}/notifications/{notificationId}` | 查询消息详情 |
| PUT | `/api/v1/projects/{projectId}/notifications/{notificationId}` | 修改消息，必须提交 `version` |
| DELETE | `/api/v1/projects/{projectId}/notifications/{notificationId}?version={version}` | 软删除消息 |

新增和修改请求字段包括 `recipientUserId`、`category`、`severity`、`title`、`content`、`targetUrl`、`sourceType`、`sourceId`、`occurredAt`；修改额外提交 `version`。接收人必须是当前项目的有效用户，`targetUrl` 只能是以 `/` 开头的站内路径。所有维护写操作和审计日志在同一数据库事务内提交。

通知类型固定为：

- `CRITICAL_VALUE`：危急值提醒
- `CONSULTATION`：会诊提醒
- `BED`：床位提醒
- `EXAM_COMPLETED`：检查完成
- `PENDING_REVIEW`：待审核

`user_notifications` 使用 `recipient_user_id + source_type + source_id` 去重。业务模块应在业务事务成功后，通过统一通知入口写入通知；不要让前端根据业务表自行推断消息。

单实例部署使用进程内 broker 实时唤醒 SSE 连接，并每 20 秒从数据库校准一次未读摘要。多实例部署应将 broker 替换为 Redis Pub/Sub、NATS 或其他消息总线；业务数据与通知写入建议进一步使用 transactional outbox，避免业务提交成功但通知发布失败。

## 护士排班

排班数据仍复用 `personnel_week_schedules` 的按日存储结构。接口保留原有 `weekDate` 参数和 `weekDates` 返回字段，以兼容旧调用方，但日期校验扩展为：

- 连续 7 天
- 连续 14 天
- 完整自然月（28 至 31 天）

前端按人员为行、日期为列展示，人员列和日期表头固定。两周和月视图只在排班表内部横向滚动，不产生页面级横向滚动。保存继续使用版本号进行并发冲突检测。
