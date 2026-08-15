# 医美状态机

所有状态操作都必须验证当前 `version`。版本不匹配返回 `409 CONCURRENT_MODIFICATION`；当前状态不允许目标状态时返回 `409 INVALID_TRANSITION`。客户端不得通过普通更新接口直接写状态。

## 预约

```text
REQUESTED -> CONFIRMED -> ARRIVED -> IN_SERVICE -> COMPLETED
```

- `REQUESTED -> CONFIRMED`：客户、开始/结束时间、人员、房间和设备均有效，资源占用提交成功。
- `CONFIRMED -> ARRIVED`：记录到店时间。
- `ARRIVED -> IN_SERVICE`：允许创建咨询或开始诊疗工作流。
- `IN_SERVICE -> COMPLETED`：写完成时间并释放不再需要的占用。
- 首期核心闭环不允许跳步。取消必须走独立取消操作并保留原因，不能伪装成状态跳转。

## 咨询方案

```text
DRAFT -> PROPOSED -> ACCEPTED
   |         |  \-> REJECTED
   |         \----> CANCELLED
   \--------------> CANCELLED
```

只有 `ACCEPTED` 方案可以生成订单；每个订单项目保存成交时的名称、编码、数量和价格快照。

## 订单

```text
DRAFT -> CONFIRMED -> PARTIALLY_PAID -> PAID -> REFUNDED
   |          |
   |          \--------------------------> PAID
   \-> CANCELLED     CONFIRMED -> CANCELLED
```

- `DRAFT -> CONFIRMED`：方案已批准，订单明细和金额校验通过。
- 支付按确认金额自动把订单推进至 `PARTIALLY_PAID` 或 `PAID`，不得由客户端猜测。
- 只有全部可退金额已退时进入 `REFUNDED`。
- 已有成功付款后不得取消订单。

## 治疗记录

```text
DRAFT -> SIGNED -> AMENDED
```

- `SIGNED` 前必须校验批准方案、付款条件、资源、操作人员权限和签名证据链。
- `SIGNED` 后原记录只读。
- `AMENDED` 通过新增 `treatment_corrections` 实现；更正前后内容、原因和批准人都必须保留。

## 随访、导入与日结

| 资源 | 状态转换 |
| --- | --- |
| 随访 | `PENDING -> COMPLETED/CANCELLED` |
| 导入 | `PENDING -> PROCESSING -> COMPLETED/FAILED`，也允许预检失败时 `PENDING -> FAILED` |
| 日结 | `OPEN -> LOCKED`；重开由具备 `Approve` 的用户执行，必须写原因和审计，重开后恢复 `OPEN` |

## 后续组织与接待状态边界

以下状态机用于约束后续模型设计，当前没有可写 API 或已注册菜单：

| 模型 | 建议状态机 | 约束 |
| --- | --- | --- |
| `CustomerOwnership` | `ACTIVE -> TRANSFERRED/ENDED` | 转交追加新归属，历史归属不覆盖 |
| `CustomerServiceRelation` | `ACTIVE -> PAUSED -> ACTIVE`，`ACTIVE/PAUSED -> ENDED` | 同一客户可同时存在不同服务角色，角色不可混用 |
| `VisitReception` | `WAITING -> CONSULTING -> IN_SERVICE -> COMPLETED`；服务开始前可 `CANCELLED` | 接待事件可引用预约，也允许现场到店；不得反向修改预约时间事实 |
| `Schedule` | `DRAFT -> PUBLISHED -> CLOSED` | 已发布排班的修改生成新版本；预约占用仍由独立资源槽控制 |
| `Store` | `PLANNED -> ACTIVE -> SUSPENDED/CLOSED` | 门店关闭不能级联删除客户、订单或治疗事实 |
