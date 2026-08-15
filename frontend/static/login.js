/**
 * 文件名称：login.js
 * 功能说明：实现登录密码可见切换、账号偏好恢复和浏览器凭据安全保存。
 */
(() => {
  "use strict";

  const form = document.querySelector("[data-login-form]");
  if (!(form instanceof HTMLFormElement)) return;

  const username = form.querySelector("[data-login-username]");
  const password = form.querySelector("[data-login-password]");
  const passwordToggle = form.querySelector("[data-login-password-toggle]");
  const remember = form.querySelector("[data-login-remember]");
  const submit = form.querySelector("[data-login-submit]");
  const submitLabel = form.querySelector("[data-login-submit-label]");
  const error = form.querySelector("[data-login-error]");
  const rememberPreferenceKey = "emis:login:remember";
  const rememberedUsernameKey = "emis:login:username";

  // readStorage 读取登录偏好；浏览器禁用本地存储时返回空值并保持登录可用。
  function readStorage(key) {
    try {
      return window.localStorage.getItem(key) || "";
    } catch (_error) {
      return "";
    }
  }

  // writeRememberPreference 只持久化勾选状态和账号，密码始终交给浏览器凭据管理器。
  function writeRememberPreference(enabled) {
    try {
      if (enabled) {
        window.localStorage.setItem(rememberPreferenceKey, "true");
        window.localStorage.setItem(rememberedUsernameKey, username.value.trim());
        return;
      }
      window.localStorage.removeItem(rememberPreferenceKey);
      window.localStorage.removeItem(rememberedUsernameKey);
    } catch (_error) {
      // 无痕模式或存储策略可能拒绝写入；不影响本次认证提交。
    }
  }

  // setPasswordVisible 切换密码输入类型，并同步按钮名称和辅助技术状态。
  function setPasswordVisible(visible) {
    password.type = visible ? "text" : "password";
    passwordToggle.setAttribute("aria-pressed", String(visible));
    passwordToggle.setAttribute("aria-label", visible ? "隐藏密码" : "显示密码");
    passwordToggle.title = visible ? "隐藏密码" : "显示密码";
  }

  // setFormError 更新登录错误提示；空消息时隐藏提示，避免占用无效空间。
  function setFormError(message) {
    const text = String(message || "").trim();
    error.textContent = text;
    error.hidden = !text;
  }

  // setFormPending 锁定重复提交并向用户反馈认证进度。
  function setFormPending(pending) {
    form.setAttribute("aria-busy", String(pending));
    submit.disabled = pending;
    submitLabel.textContent = pending ? "正在登录" : "登录平台";
  }

  // supportsCredentialStore 判断当前浏览器是否支持受保护的密码凭据存储。
  function supportsCredentialStore() {
    return typeof window.PasswordCredential === "function" && typeof navigator.credentials?.store === "function";
  }

  // storeCredential 在服务端确认认证成功后保存凭据，避免记录错误密码。
  async function storeCredential() {
    if (!supportsCredentialStore()) return;
    const credential = new window.PasswordCredential({
      id: username.value.trim(),
      name: username.value.trim(),
      password: password.value,
    });
    try {
      await navigator.credentials.store(credential);
    } catch (_error) {
      // 用户拒绝保存或浏览器策略阻止时，保留原生登录流程。
    }
  }

  // restoreCredential 从浏览器密码管理器恢复已授权保存的账号密码。
  async function restoreCredential() {
    if (!remember.checked || typeof navigator.credentials?.get !== "function") return;
    try {
      const credential = await navigator.credentials.get({ password: true, mediation: "optional" });
      if (!credential || credential.type !== "password") return;
      username.value = credential.id || username.value;
      password.value = credential.password || "";
    } catch (_error) {
      // 浏览器不允许静默读取时继续使用账号回填和原生自动完成。
    }
  }

  // responseError 从服务端登录页提取安全错误消息，不暴露响应实现细节。
  function responseError(markup, status) {
    const parsed = new DOMParser().parseFromString(String(markup || ""), "text/html");
    return parsed.querySelector("[data-login-error]")?.textContent.trim() || `登录失败（${status}）`;
  }

  // submitLogin 在支持凭据 API 时异步认证，成功后再保存密码；其他浏览器使用原生表单和密码管理器。
  async function submitLogin(event) {
    const shouldRemember = remember.checked;
    writeRememberPreference(shouldRemember);
    if (!supportsCredentialStore()) return;

    event.preventDefault();
    event.stopPropagation();
    setFormError("");
    setFormPending(true);
    let navigating = false;
    try {
      const response = await fetch(form.action, {
        method: "POST",
        body: new URLSearchParams(new FormData(form)),
        credentials: "same-origin",
        headers: { Accept: "text/html" },
      });
      const destination = new URL(response.url, window.location.href);
      const authenticated = response.ok
        && response.redirected
        && destination.origin === window.location.origin
        && destination.pathname !== "/login";
      if (!authenticated) {
        setFormError(responseError(await response.text(), response.status));
        password.focus();
        password.select();
        return;
      }

      if (shouldRemember) await storeCredential();
      navigating = true;
      window.location.assign(`${destination.pathname}${destination.search}${destination.hash}`);
    } catch (_error) {
      setFormError("网络连接异常，请稍后重试");
    } finally {
      if (!navigating) setFormPending(false);
    }
  }

  const remembered = readStorage(rememberPreferenceKey) === "true";
  remember.checked = remembered;
  if (remembered) username.value = readStorage(rememberedUsernameKey) || username.value;
  void restoreCredential();

  passwordToggle.addEventListener("click", () => {
    setPasswordVisible(password.type === "password");
    password.focus();
  });
  form.addEventListener("submit", submitLogin);
})();
