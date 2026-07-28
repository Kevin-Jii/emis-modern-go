<!--
文件名称：patient-list.md
功能说明：记录患者列表相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 患者列表接口与字段

## 权限边界

患者列表属于项目业务模块 `PATIENT`。查询需要当前项目的业务权限位：

```text
{project_id}:PATIENT:{permission_mask}
```

查询位为 `1 << 0`，例如 `101:PATIENT:0001`。超级管理员可跨项目查询，但普通角色仍受 `roles.data_scope` 约束：`ALL`、部门树、部门、自定义部门或本人。数据筛选在数据库查询中执行，不在返回后再裁剪。

## 新接口

```text
GET /api/v1/projects/{projectId}/patients
GET /api/v1/projects/{projectId}/patients/fields
```

列表响应使用平台统一分页结构，并临时兼容旧 Vue 的 `page.total`：

```json
{
  "code": 200,
  "message": "success",
  "data": {"rows": [], "total": 0, "pageNum": 1, "pageSize": 20},
  "page": { "pageNum": 1, "pageSize": 20, "total": 0 },
  "total": 0
}
```

默认 `pageNum=1`、`pageSize=20`，最大 `pageSize=100`。支持的主要查询参数为：`startTime`、`endTime`、`condition`、`cstNam`、`vstCad`、`cstDspCod`、`emgDepCod`、`emgFkCode`、`arvChlCod`、`grnChl`、`ageType`、`ageOne`、`ageTwo`、`usingBed`、`noWriteWs`、`shenqianStatus`、`lssyFlag`、`classiFication`、`twiceTriage`。

绿色通道列表使用 `GET /api/v1/projects/{projectId}/triage-room/emg-inf-list-by-grn-chl`，服务端固定筛选 `grnChl=1` 并复用 `PATIENT` 查询权限。当前只返回统一患者表已有字段；旧页面的通道开始/结束时间、通道类别编辑仍未接入统一写接口。

旧 Vue 的预检患者列表与新版正序患者列表共 4 个包装函数已切换到该 GET 接口。Adapter 明确筛选查询字段，不再传递 `access_token`、`empid`、`hospitalrdn` 或所有权字段；正序版本固定提交 `cqTimeSort=asc`。

## 旧接口兼容

以下 POST 接口复用同一查询模型和权限检查：

| 旧接口 | `data` 形状 |
| --- | --- |
| `/emis/emg/getemplistbypage.json` | `data` 为患者数组 |
| `/emis/emg/getemplistbypageEmgDatAsc.json` | `data` 为患者数组 |
| `/emis/emg/getLqEmgListByPageAndConditons.json` | `data` 为患者数组 |
| `/emis/emg/pageLgLqPatient.json` | `data.list` 为患者数组，`data.pjZlsj` 为平均滞留时间占位字段 |

旧接口请求如果没有显式传 `projectId` 或 `systemid`，会优先使用当前用户唯一可访问项目，开发环境再回退到 EMIS `systemid=2001705` 对应项目；不会把一个项目的权限合并到另一个项目。

## 字段

`/fields` 返回以下字段元数据。`sensitive=true` 表示字段属于患者隐私数据，调用方必须按实际岗位和数据范围使用。

| Key | 含义 | 类型 | 查询 | 敏感 |
| --- | --- | --- | --- | --- |
| `patientId` | 平台患者记录主键 | integer | 否 | 否 |
| `projectId` | 项目 ID | integer | 否 | 否 |
| `emgSeq` | 急诊就诊序号 | integer | 否 | 否 |
| `bingrenid` | 病人 ID | string | 否 | 否 |
| `vstCad` | 就诊卡号 | string | 是 | 否 |
| `mzh` | 门诊号码 | string | 否 | 否 |
| `binganhao` | 病案号 | string | 否 | 否 |
| `sqlInpatientNum` | 住院号 | string | 否 | 否 |
| `cstNam` | 患者姓名 | string | 是 | 否 |
| `cstSexCod` / `cstSexCodName` | 性别编码 / 名称 | string | 否 | 否 |
| `idNbr` | 身份证号 | string | 否 | 是 |
| `pheNbr` | 电话号码 | string | 否 | 是 |
| `cstAdr` | 患者地址 | string | 否 | 是 |
| `bthDat` | 出生年月 | date | 否 | 是 |
| `cstAge` / `cstAgeCod` / `cstAgeCodeNam` | 年龄、单位编码、单位名称 | string | 年龄值可筛选 | 否 |
| `emgDat` | 预检/收治日期 | datetime | 是 | 否 |
| `emgDepCod` / `emgDepCodName` | 急诊分级编码 / 名称 | string | 编码可筛选 | 否 |
| `emgAreCodName` | 急诊区域 | string | 否 | 否 |
| `emgFkCode` / `emgFkCodName` | 分科编码 / 名称 | string | 编码可筛选 | 否 |
| `preDgnCod` | 初步印象或主诉 | string | 否 | 否 |
| `hisYsZd` | 医生诊断 | string | 否 | 否 |
| `cstDspCod` / `cstDspCodName` | 首诊/转归编码 / 名称 | string | 编码可筛选 | 否 |
| `cstDspCodNameNew` | 转归名称 | string | 否 | 否 |
| `cstHzqx` / `cstHzqxName` | 患者去向编码 / 名称 | string | 编码可筛选 | 否 |
| `classiFication` / `classiFicationName` | 患者分类编码 / 名称 | string | 编码可筛选 | 否 |
| `arvChlCod` / `arvChlCodName` | 送入方式编码 / 名称 | string | 编码可筛选 | 否 |
| `grnChl` / `grnChlName` | 绿色通道编码 / 名称 | string | 否 | 否 |
| `hlNum` / `wsNum` | 护理文书数 / 病历文书数 | string | 否 | 否 |
| `rqDate` | 入抢时间 | datetime | 否 | 否 |
| `rgDate` | 入观时间 | datetime | 否 | 否 |
| `sqlDat` | 转归时间 | datetime | 否 | 否 |
| `hzqxDat` | 患者去向时间 | datetime | 否 | 否 |
| `jhsj` / `jzsj` | 叫号时间 / 就诊时间 | datetime | 否 | 否 |
| `docDat` / `rcsj` | 文书时间 / 入床时间 | datetime | 否 | 否 |
| `lgZlsjStr` / `lqZlsjStr` | 留观 / 留抢滞留时间 | string | 否 | 否 |
| `lqBedNam` | 抢床 | string | 否 | 否 |
| `fssBedNam` | 复苏床 | string | 否 | 否 |
| `lgBedNam` | 留观床 | string | 否 | 否 |
| `frlgBedNam` | 发热留观床 | string | 否 | 否 |
| `cyBed` / `bedNum` / `emgBed` | 出床 / 床位号 / 急诊床位 | string | 否 | 否 |
| `preUsrNam` | 分诊护士 | string | 否 | 否 |
| `doctorName` | 负责医生 | string | 否 | 否 |
| `modUsrNam` | 修改人 | string | 否 | 否 |
| `shenqianrName` | 审签人 | string | 否 | 否 |
| `shenqianStatus` | 审签状态 | string | 是 | 否 |
| `szStatus` | 首诊状态编码 | string | 是 | 否 |
| `noWriteWs` | 未写病历标识 | string | 是 | 否 |
| `lssyFlag` | 临时输液标识 | string | 是 | 否 |
| `newEmisFlag` | 新 EMIS 标识 | string | 否 | 否 |
| `twiceTriage` | 二次分诊标识 | string | 是 | 否 |
| `state` | 患者状态 | string | 否 | 否 |

## 数据落库

新库由 `migrations/001_init.sql` 创建 `patients` 表，`006_patient_twice_triage.sql` 增加项目级二次分诊筛选字段和联合索引。当前表是统一契约存储，接医院业务库时只需要将医院 EMIS 字段映射到该表或替换 `Store.ListPatients`，HTTP 路径、返回字段和权限检查保持不变。表中的 `department_id` 与 `owner_user_id` 只服务于行级权限判断，不作为患者字段返回。
