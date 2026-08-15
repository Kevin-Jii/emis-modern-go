/**
 * 文件名称：login.js
 * 功能说明：实现登录密码可见切换、滑动验证、账号偏好恢复和浏览器原生密码管理器兼容。
 */
(() => {
  "use strict";

  const form = document.querySelector("[data-login-form]");
  if (!(form instanceof HTMLFormElement)) return;

  const username = form.querySelector("[data-login-username]");
  const password = form.querySelector("[data-login-password]");
  const passwordToggle = form.querySelector("[data-login-password-toggle]");
  const slider = form.querySelector("[data-login-slider]");
  const sliderInput = form.querySelector("[data-login-slider-input]");
  const sliderLabel = form.querySelector("[data-login-slider-label]");
  const remember = form.querySelector("[data-login-remember]");
  const submit = form.querySelector("[data-login-submit]");
  const submitLabel = form.querySelector("[data-login-submit-label]");
  const error = form.querySelector("[data-login-error]");
  const rememberPreferenceKey = "emis:login:remember";
  const rememberedUsernameKey = "emis:login:username";
  let sliderComplete = false;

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

  // setSliderProgress 同步滑块数值、视觉进度和辅助技术可读状态。
  function setSliderProgress(value) {
    const progress = sliderComplete ? 100 : Math.min(100, Math.max(0, Number(value) || 0));
    const verified = progress >= 100;
    sliderComplete = verified;
    sliderInput.value = String(verified ? 100 : progress);
    slider.style.setProperty("--login-slider-progress", `${verified ? 100 : progress}%`);
    slider.classList.toggle("is-verified", verified);
    sliderLabel.textContent = verified ? "验证通过" : "按住滑块，向右拖动";
    sliderInput.setAttribute("aria-valuetext", verified ? "验证通过" : `已滑动 ${Math.round(progress)}%`);
  }

  // resetSlider 将未完成或失败后的验证恢复到起点，要求重新进行完整拖动。
  function resetSlider() {
    sliderComplete = false;
    setSliderProgress(0);
  }

  // sliderIsVerified 判断滑块是否已到达终点，作为前端提交和服务端字段的共同约束。
  function sliderIsVerified() {
    return slider.classList.contains("is-verified") && sliderInput.value === "100";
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

  // submitLogin 校验滑块并保留原生表单提交，使 Chrome 能识别成功跳转并安全保存密码。
  function submitLogin(event) {
    if (!sliderIsVerified()) {
      event.preventDefault();
      event.stopPropagation();
      setFormError("请先完成滑动验证");
      sliderInput.focus();
      return;
    }

    const shouldRemember = remember.checked;
    writeRememberPreference(shouldRemember);
    setPasswordVisible(false);
    setFormError("");
    setFormPending(true);
  }

  const remembered = readStorage(rememberPreferenceKey) === "true";
  remember.checked = remembered;
  if (remembered) username.value = readStorage(rememberedUsernameKey) || username.value;
  resetSlider();

  passwordToggle.addEventListener("click", () => {
    setPasswordVisible(password.type === "password");
    password.focus();
  });
  sliderInput.addEventListener("input", () => setSliderProgress(sliderInput.value));
  sliderInput.addEventListener("pointerup", () => {
    if (!sliderIsVerified()) resetSlider();
  });
  sliderInput.addEventListener("pointercancel", resetSlider);
  form.addEventListener("submit", submitLogin);
  window.addEventListener("pageshow", () => setFormPending(false));
})();
