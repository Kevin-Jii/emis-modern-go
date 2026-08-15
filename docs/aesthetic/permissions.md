# 医美权限矩阵

标准位从低到高固定为 `Query=1`、`Create=2`、`Update=4`、`Delete=8`、`Export=16`、`Import=32`、`Approve=64`。权限判断必须同时满足登录有效、用户可访问 `projectId`、项目数据范围允许和模块位允许；平台超级管理员及项目管理员按现有规则放行。

## 模块

| 模块 | 业务范围 | 页面支持位 |
| --- | --- | --- |
| `AESTHETIC_CUSTOMER` | 客户搜索、档案、标签、敏感字段访问 | Query/Create/Update/Delete/Export |
| `AESTHETIC_CATALOG` | 服务项目、价格、套餐和资源配置 | Query/Create/Update/Delete/Export |
| `AESTHETIC_APPOINTMENT` | 预约、到店、资源占用 | Query/Create/Update/Delete/Export |
| `AESTHETIC_CONSULTATION` | 咨询记录、方案和批准 | Query/Create/Update/Approve |
| `AESTHETIC_TREATMENT` | 治疗执行、影像、同意书、签名和更正 | Query/Create/Update/Approve |
| `AESTHETIC_ORDER` | 订单创建、确认、取消和查询 | Query/Create/Update/Export/Approve |
| `AESTHETIC_CASHIER` | 线下支付确认、退款、日结和重开 | Query/Create/Update/Export/Approve |
| `AESTHETIC_FOLLOWUP` | 随访队列、执行和结果 | Query/Create/Update/Delete/Export |
| `AESTHETIC_REPORT` | 运营首页、经营报表 | Query/Export |
| `AESTHETIC_IMPORT` | 模板下载、预检、错误报告和批次提交 | Query/Create/Import/Approve |

## 标准角色模板

下表是 `084_aesthetic_application.sql` 新建但不自动分配给用户的模板。`Q/C/U/D/E/I/A` 分别表示七个标准位，`-` 表示没有该模块授权。

| 模块 | 门诊负责人 | 咨询师 | 收银员 | 治疗人员 | 随访专员 |
| --- | --- | --- | --- | --- | --- |
| CUSTOMER | Q/C/U/D/E/I/A | Q/C/U | Q | Q | Q |
| CATALOG | Q/C/U/D/E/I/A | Q | - | - | - |
| APPOINTMENT | Q/C/U/D/E/I/A | Q/C/U | - | Q/U | - |
| CONSULTATION | Q/C/U/D/E/I/A | Q/C/U/A | - | Q | - |
| TREATMENT | Q/C/U/D/E/I/A | Q | - | Q/C/U/A | Q |
| ORDER | Q/C/U/D/E/I/A | Q/C | Q/U | - | - |
| CASHIER | Q/C/U/D/E/I/A | - | Q/C/U/E/A | - | - |
| FOLLOWUP | Q/C/U/D/E/I/A | Q/C/U | - | Q/C/U | Q/C/U |
| REPORT | Q/C/U/D/E/I/A | Q/E | Q/E | - | - |
| IMPORT | Q/C/U/D/E/I/A | - | - | - | - |

退款、日结重开、治疗更正批准和导入正式提交必须检查 `Approve`；导入文件上传还必须检查 `Import`。平台文件用途映射为：`IMPORT_* -> AESTHETIC_IMPORT`、`CUSTOMER_* -> AESTHETIC_CUSTOMER`、治疗/同意/签名/术前术后资料 -> `AESTHETIC_TREATMENT`。
