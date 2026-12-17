# EMIS 医疗业务平台与服务

统一身份平台 + 急诊 / 院前急救 / 医美 / 动态表单五个粗粒度微服务，一套认证（Ed25519 JWT + JWKS + introspection），五库独立。

![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![chi](https://img.shields.io/badge/chi-v5-00ADD8?logo=go&logoColor=white)
![Templ](https://img.shields.io/badge/Templ-v0.3-6B4FBB)
![Casbin](https://img.shields.io/badge/Casbin-v2-2E7D32)
![MySQL](https://img.shields.io/badge/MySQL-8.0-4479A1?logo=mysql&logoColor=white)
![Goose](https://img.shields.io/badge/Goose-v3.27-FF6F00)
![zap](https://img.shields.io/badge/zap-v1.27-000000)
![JWT](https://img.shields.io/badge/JWT-Ed25519-000000?logo=jsonwebtokens&logoColor=white)
![OpenAPI](https://img.shields.io/badge/OpenAPI-Swagger-85EA2D?logo=swagger&logoColor=black)
![Excelize](https://img.shields.io/badge/Excelize-v2-217346?logo=microsoftexcel&logoColor=white)
![Podman](https://img.shields.io/badge/Podman-Compose-892CA0?logo=podman&logoColor=white)
![Nginx](https://img.shields.io/badge/Nginx-Gateway-009639?logo=nginx&logoColor=white)
![GitHub Actions](https://img.shields.io/badge/GitHub%20Actions-CI%2FCD-2088FF?logo=githubactions&logoColor=white)
![GHCR](https://img.shields.io/badge/GHCR-Images-181717?logo=github&logoColor=white)
![mTLS](https://img.shields.io/badge/mTLS-Internal%20CA-1565C0)

| 服务 | 入口 | 端口 | 数据库 |
| --- | --- | ---: | --- |
| 平台 | `cmd/platform` | 8921 | `emis_auth` |
| 急诊 | `cmd/emergency` | 8922 | `emis_emergency` |
| 急救 | `cmd/firstaid` | 8923 | `emis_firstaid` |
| 医美 | `cmd/aesthetic` | 8924 | `emis_aesthetic` |
| 动态表单 | `cmd/forms` | 8900 | `emis_forms` |

## 文档

- [项目总览](docs/overview.md)：定位、架构、权限流程、快速启动、常用地址
- [项目架构](docs/architecture.md) · [服务边界](docs/service-boundaries.md) · [权限模型](docs/permissions.md)
- [微服务拆分方案](docs/microservice-split-plan.md) · [微服务迁移说明](docs/microservice-migration.md)
- [开发与部署](docs/development.md) · [生产部署 Runbook](deploy/README.md)
- [API 文档](docs/api.md) · [OpenAPI](docs/openapi.yaml)

完整文档：https://tower.usove.online:18714/

## License

[MIT](LICENSE)
