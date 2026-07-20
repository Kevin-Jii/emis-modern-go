# third_login_for_szyyy migration boundary

The legacy route is `/thirdLoginForSyzyy`. Its page submits a username and password to `/emis/sso/getToken.json`; the related SSO page obtains a password from `/emis/emrbase/freeLogin.json` and may receive `ygdm`, `systemId`, `hospitalCode`, or an opaque `CanShuZ` query value.

The new REST boundary is `POST /api/v1/projects/{projectId}/third-login-for-szyyy/entry`. It accepts only the non-secret context fields `employeeNo`, `systemId`, `hospitalCode`, and an optional `contextSource`. It requires the project-scoped custom permission `{projectId}:THIRD_LOGIN_FOR_SZYYY:ENTRY`.

After authentication, permission, and input validation, the endpoint returns HTTP 501 with module metadata. The service does not accept or generate passwords, client credentials, access tokens, third-party URLs, or business data. The blocker is the absence of a verified upstream SSO token contract, credential ownership, and post-login target route in the old system and current Go service.
