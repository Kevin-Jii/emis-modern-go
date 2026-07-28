<!--
文件名称：project-dictionaries.md
功能说明：说明项目字典的数据结构、维护接口、权限边界和页面使用方式。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 项目业务字典契约

## 作用域

平台管理端的 `dict_types`、`dict_data` 是字典维护的统一来源；业务页面使用的院区字典存放在 `project_dictionary_types`、`project_dictionary_items`。业务查询始终带 `project_id`，不会合并其他院区的字典。平台字典新增、修改、删除时，后端在同一事务中同步所有项目投影；服务启动时也会修复已有投影中的缺失和残留数据。

`007_project_dictionaries.sql` 首次执行时把已有平台字典复制为每个现有项目的初始快照。认证平台的 `/dictionaries` 页面按字典类型提供“维护字典数据”入口，字典类型和字典项的写入会同步到项目投影；项目投影中的部门、负责人等项目字段不会被平台同步覆盖。

## 接口

```text
GET /api/v1/projects/{projectId}/dictionaries/items?typeCodes=CST_SEX_COD,CST_AGE_COD
Authorization: Bearer <token>
```

`typeCodes` 必须包含 1 至 100 个逗号分隔编码，可用字符为字母、数字、下划线、点、冒号和连字符。服务端去重、排序，并为没有数据的请求编码返回空数组：

```json
{
  "code": 200,
  "message": "success",
  "data": {
    "typeCodes": ["CST_AGE_COD", "CST_SEX_COD"],
    "itemsByType": {
      "CST_AGE_COD": [],
      "CST_SEX_COD": [
        {
          "id": 1,
          "projectId": 101,
          "typecode": "CST_SEX_COD",
          "infocode": "1",
          "info": "女",
          "remark": "",
          "parentcode": "",
          "orderNum": 10,
          "status": "0",
          "version": 1
        }
      ]
    }
  }
}
```

字典选项是多个业务页面共享的非敏感参考数据。用户必须在同一项目至少拥有一个业务模块的 Query 位；此权限只允许读取参考值，不代表拥有认证平台字典维护权限。超级管理员和项目管理员按现有规则拥有全部项目业务权限。

## Vue 兼容

旧 Vue 的公共字典方法及挂号、预检、抢救、留观、医生工作站和护士工作站中 16 个重复字典包装均已切换该 GET 接口，当前合计 20 个包装函数。`src/api/dictionary-contract.js` 负责把统一响应适配成旧页面依赖的两种结构：

```text
批量：res.data.CST_SEX_COD -> DictionaryItem[]
单个：res.data -> DictionaryItem[]
```

请求不再携带 `access_token`、`empid`、`hospitalrdn`，项目 ID 来自登录后的项目上下文。旧 `getDictionaryTypeList` 当前没有页面引用，继续标记为 `UNUSED_LEGACY`，在没有调用语义前不生成虚构实现。业务字典维护 API 文件仍需按具体页面的写入语义逐步迁移，但认证平台维护页已经不再只写全局表而不更新项目投影。
