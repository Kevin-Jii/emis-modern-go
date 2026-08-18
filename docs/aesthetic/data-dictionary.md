# 医美数据字段字典

## 通用约定

| 项目     | 约定                                                                                 |
| -------- | ------------------------------------------------------------------------------------ |
| 项目隔离 | 所有本地业务唯一键和关联键均包含 `project_id`                                        |
| 外部标识 | 平台用户、部门、MPI、文件标识只保存数值或字符串，不建跨服务外键                      |
| 乐观锁   | 可修改表使用 `version BIGINT UNSIGNED`，初始值 1                                     |
| 审计     | 业务表保存创建人、更新人和微秒时间；关键操作追加写入 `audit_logs` 与 `outbox_events` |
| 软删除   | 主数据通过 `deleted_at` 或状态停用，财务、签名和审计记录禁止物理删除                 |
| 金额     | `DECIMAL(18,2)`、CNY、非负；API 使用如 `"100.00"` 的字符串                           |
| 时间     | 数据库存业务本地时间，解释时区固定 `Asia/Shanghai`；Excel 使用 `yyyy-mm-dd hh:mm:ss` |

## 组织与服务关系边界

集团、机构、项目、部门和员工身份由平台拥有。医美库中的 `project_id`、`external_*` 标识、顾问/治疗/随访人员 ID 都是外部引用，不建跨服务外键、不保存平台人员档案副本。门店是医美经营场所，不等于平台项目；`009_store_reception_scheduling.sql` 已增加本地门店投影、客户归属、服务关系、到店接待、班次和员工排班基础表及对应领域模型，但这些模型的 CRUD API 尚未注册。

下列概念必须保持独立，不得用一个“负责人”字段混用：

| 模型                      | 含义                                        | 与现行表的关系                                                                                           |
| ------------------------- | ------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `CustomerOwnership`       | 客户归属及转交历史，回答“客户当前归谁经营”  | `customer_ownerships` 已落库；不能从 `customers.created_by` 推导，CRUD API 尚未上线                      |
| `CustomerServiceRelation` | 客户与管家、顾问、治疗人员等多角色服务关系  | `customer_service_relations` 已落库；业务记录操作者只代表该次事实，CRUD API 尚未上线                     |
| `VisitReception`          | 一次到店接待/排队事件，可来自预约或现场到店 | `visit_receptions` 已落库并可关联预约；CRUD API 尚未上线                                                 |
| `Appointment`             | 对未来时段和资源的承诺                      | 已由 `appointments`、资源绑定和时间槽实现                                                                |
| `Schedule`                | 人员/房间/设备的可工作时间，不等于预约占用  | `shift_definitions`、`employee_schedules` 和扩展后的 `resource_work_schedules` 已落库；CRUD API 尚未上线 |
| `Store`                   | 医美经营场所、营业时间和经营归属            | `aesthetic_stores` 已作为平台门店的本地投影落库，不复制平台机构主数据；CRUD API 尚未上线                 |

## 客户与目录

| 表              | 关键字段                                                                                                                                                                                                             | 规则                                                                                                              |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `customers`     | `customer_no`、`mpi_patient_id`、`identity_number`、`full_name`、`preferred_name`、`mobile`、`wechat_id`、`gender`、`birth_date`、`source`、`membership_level`、`allergy_notes`、`risk_notes`、`tags_json`、`status` | `customer_no` 项目内唯一；非空手机号经去空格后项目内唯一；手机号命中时不得新建重复客户，证件/MPI 冲突进入人工复核 |
| `catalog_items` | `item_code`、`item_name`、`category_code`、`description`、`price`、`duration_minutes`、`tax_category_code`、`status`                                                                                                 | 项目编码唯一；价格不得为负，时长不超过 1440 分钟                                                                  |
| `packages`      | `package_code`、`package_name`、`description`、`price`、`valid_days`、`status`                                                                                                                                       | 项目编码唯一；`valid_days=0` 表示按项目政策解释，不由导入器猜测失效日                                             |
| `package_items` | `package_id`、`catalog_item_id`、`quantity`、`unit_price`、`sort_order`                                                                                                                                              | `unit_price` 是套餐配置时快照；同一套餐服务项目仅一行                                                             |

客户套餐余额和权益不得直接覆写汇总余额。迁移输入必须转换为带 `batch_no` 的期初权益/台账记录；在对应台账迁移上线前，导入任务只允许预检，不允许提交余额数据。

## 资源、预约与咨询方案

| 表                           | 关键字段                                                                                                                                                              | 规则                                                                                                 |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| `resources`                  | `resource_code`、`resource_type`、`resource_name`、`external_user_id`、`department_id`、`location`、`slot_minutes`、`capacity`、`status`                              | `resource_type` 首期为 `STAFF`、`ROOM`、`EQUIPMENT`；人员资源只引用平台用户标识                      |
| `appointments`               | `appointment_no`、`customer_id`、`appointment_type`、`scheduled_start`、`scheduled_end`、`provider_user_id`、`consultant_user_id`、`department_id`、`status`、`notes` | 结束时间必须晚于开始时间；更新使用版本；到店、开始服务、完成时间由状态迁移写入                       |
| `appointment_resources`      | `appointment_id`、`resource_id`、`reservation_status`、`held_until`                                                                                                   | 每个预约绑定人员、房间、设备；取消时释放占用                                                         |
| `appointment_resource_slots` | `appointment_resource_id`、`resource_id`、`slot_start`、`slot_end`                                                                                                    | `(project_id, resource_id, slot_start)` 唯一，资源与日期锁行后物化时间槽，用数据库唯一键阻止并发重叠 |
| `treatment_plans`            | `customer_id`、`appointment_id`、`plan_no`、`title`、`summary`、`owner_user_id`、`consultant_user_id`、`valid_until`、`status`、`approved_at`                         | 首期咨询结论随方案保存；只有获客接受/批准后的方案可生成订单                                          |
| `treatment_plan_items`       | `catalog_item_id`、`package_id`、`quantity`、`list_price`、`discount`、`final_price`、`notes`                                                                         | `final_price = list_price - discount`；保留咨询成交时价格                                            |

## 订单与收退款

| 表                              | 关键字段                                                                                                                                                | 规则                                                                                         |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `orders`                        | `order_no`、`customer_id`、`treatment_plan_id`、`currency`、`subtotal`、`discount`、`total`、`paid`、`refunded`、`status`、`placed_at`、`closed_at`     | `total = subtotal - discount`、`paid <= total`、`refunded <= paid`；订单状态不可跳跃         |
| `order_items`                   | `item_type`、`item_code`、`item_name`、`quantity`、`unit_price`、`discount`、`total`、`fulfilled_quantity`                                              | 保存成交价格、名称和编码快照；`total = unit_price * quantity - discount`                     |
| `payments`                      | `payment_no`、`order_id`、`idempotency_key`、`payment_provider`、`payment_method`、`provider_transaction_no`、`amount`、`currency`、`status`、`paid_at` | 追加写；首期 provider 为人工线下确认；同项目、操作类型、幂等键唯一                           |
| `refunds`                       | `refund_no`、`order_id`、`payment_id`、`idempotency_key`、`amount`、`reason`、`status`、`requested_at`、`completed_at`                                  | 必须引用原支付；累计成功退款不得超过该支付已确认金额                                         |
| `account_ledger`                | `entry_type`、`direction`、`amount`、`business_date`、订单/支付/退款引用、`import_job_id`、`source_batch_no`、`source_row_no`                           | 资金事实追加写；期初余额只能写 `OPENING_BALANCE`，必须保留导入批次和源行，不直接维护余额字段 |
| `customer_package_entitlements` | `customer_id`、`package_id`、`catalog_item_id`、购买/剩余数量、有效期、`source_batch_no`、`source_row_no`、`import_job_id`                              | 迁移权益追加写；项目、批次和源行唯一，不覆盖既有权益事实                                     |

## 治疗、证据与随访

| 表                      | 关键字段                                                                                                                                                                                                                                                                         | 规则                                                                                                 |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| `treatment_records`     | `record_no`、`customer_id`、`appointment_id`、`order_item_id`、`treatment_plan_item_id`、`catalog_item_id`、`practitioner_user_id`、`treatment_started_at`、`treatment_ended_at`、`treatment_site`、`parameters_json`、`procedure_notes`、`outcome_notes`、`status`、`signed_at` | 签署后原记录不可修改；更正只能追加                                                                   |
| `treatment_signatures`  | `treatment_record_id`、`signer_role`、`signer_user_id`、`signer_name`、`signature_method`、`signature_digest`、`signed_content_hash`、`signer_ip`、`user_agent`、`signed_at`                                                                                                     | 两个摘要均为 64 位 SHA-256；固定签署人、角色、方式、内容、客户端和时间证据                           |
| `treatment_corrections` | `treatment_record_id`、`correction_no`、`reason`、`before_json`、`after_json`、`requested_by`、`approved_by`、`status`                                                                                                                                                           | 追加写；保留更正前后完整快照，不覆盖签署记录                                                         |
| `treatment_attachments` | `treatment_record_id`、平台 `file_id`、`file_sha256`、`purpose`、`business_type`、`business_id`                                                                                                                                                                                  | 用途为 `CONSENT`、`BEFORE_PHOTO`、`AFTER_PHOTO`、`CLINICAL_DOCUMENT`；下载权限由平台文件服务再次校验 |
| `follow_ups`            | `customer_id`、`treatment_record_id`、`follow_up_type`、`channel`、`due_at`、`assignee_user_id`、`status`、`outcome`、`completed_at`                                                                                                                                             | 完成治疗后自动生成；完成或取消必须通过状态操作                                                       |

## 运营、导入与审计

| 表                | 关键字段                                                                                                                                                        | 规则                                                                         |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| `daily_closures`  | `business_date`、`status`、`order_count`、`payment_count`、`gross`、`refund`、`net`、`lock_token`、`locked_by`、`locked_at`、`reopened_by`、`reopened_at`       | 项目与业务日唯一；`net = gross - refund`；锁定后业务日不可入账               |
| `import_jobs`     | `operation_type`、`idempotency_key`、`source_type`、`source_file_name`、`source_digest`、`status`、行数统计、`checkpoint_json`、`error_summary`                 | 先预检后提交；同项目、操作类型、幂等键唯一；错误报告保留原始行号             |
| `import_job_rows` | `import_job_id`、`row_number`、`raw_json`、`validation_status`、错误码和错误信息                                                                                | 预检保存结构化原始行；提交时在串行化事务内重新校验，任一行失败则整个批次回滚 |
| `audit_logs`      | `aggregate_type`、`aggregate_id`、`action`、`actor_user_id`、`request_id`、`trace_id`、`source_ip`、`before_json`、`after_json`、`metadata_json`、`occurred_at` | 追加写；敏感字段读取、签名、退款、日结重开和文件访问必须审计                 |
| `outbox_events`   | `event_id`、`aggregate_type`、`aggregate_id`、`event_type`、`project_id`、`idempotency_key`、`payload`、投递时间与次数                                          | 与业务写入同事务提交；发布成功仅写 `published_at`，失败重试不丢事件          |

`AestheticStore`、`CustomerOwnership`、`CustomerServiceRelation`、`VisitReception`、`ShiftDefinition` 和 `EmployeeSchedule` 已由 `009_store_reception_scheduling.sql` 与领域模型实现数据基础，但当前 `internal/aestheticapi/server.go` 尚未注册其 CRUD API。调用方不得自行拼接未发布端点，也不得通过 JSON 扩展字段或复用创建人、顾问、资源地点等字段绕过这些模型。
