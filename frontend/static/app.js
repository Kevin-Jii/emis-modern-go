/**
 * 文件名称：app.js
 * 功能说明：实现管理后台与门户页面的通用交互、菜单持久化、表单提交和加载状态管理。
 * Git 用户：Sigma <jeckwell@126.com>
 * 记录时间：2026-07-29 03:22:48 +0800
 */
(() => {
  "use strict";

  const state = {
    closingDrawer: false,
    accountDialogInvoker: null,
    menuDialogDestination: "",
    finishedHtmxRequests: new WeakSet(),
    htmxRequests: 0,
    progressTimer: null,
    progressTrickle: null,
    progressValue: 0,
    progressActive: false,
    prefetchedURLs: new Set(),
    loadingTextTimer: null,
    loadingBpmTimer: null,
    loadingTextIndex: 0,
    reducedMotion: window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  };

  const loadingTexts = ["正在加载病历…", "正在同步医嘱…", "正在核对检验结果…", "正在准备诊疗工作台…", "正在连接医疗服务…"];

  const menuStoragePrefix = "emis:selected-menu:";
  const projectScopedMenuPaths = new Set(["/project-menus", "/roles", "/departments", "/knowledge-base", "/surgery-dictionary", "/disease-dictionary", "/medications"]);

  if (window.gsap?.matchMedia) {
    const media = window.gsap.matchMedia();
    media.add({ reduceMotion: "(prefers-reduced-motion: reduce)" }, (context) => {
      state.reducedMotion = Boolean(context.conditions.reduceMotion);
    });
  }

  // duration 根据“减少动态效果”偏好返回动画时长，启用无动画模式时统一返回零。
  const duration = (value) => (state.reducedMotion ? 0 : value);
  // progressElement 返回顶部细进度条元素，与医疗全屏 loading 并存做即时反馈。
  const progressElement = () => document.getElementById("nav-progress");
  // loadingElement 返回医疗主题全屏 loading 遮罩。
  const loadingElement = () => document.getElementById("global-loading");

  // menuContextElement 执行菜单上下文，并保持调用方约定的输入、输出和错误边界。
  function menuContextElement() {
    return document.querySelector("[data-menu-context]");
  }

  // menuStorageKey 执行菜单，并保持调用方约定的输入、输出和错误边界。
  function menuStorageKey(context) {
    const userID = context?.dataset.menuUserId || "anonymous";
    return `${menuStoragePrefix}${userID}`;
  }

  // readSelectedMenu 读取相关菜单，并保持调用方约定的输入、输出和错误边界。
  function readSelectedMenu(context) {
    try {
      const value = window.localStorage.getItem(menuStorageKey(context));
      return value ? JSON.parse(value) : null;
    } catch (_error) {
      return null;
    }
  }

  // writeSelectedMenu 仅持久化同源菜单地址及其项目标识；存储不可用时静默降级，不阻断页面导航。
  function writeSelectedMenu(context, url) {
    if (!context || !url || url.origin !== window.location.origin) return;
    const record = {
      href: `${url.pathname}${url.search}${url.hash}`,
      path: url.pathname,
      projectId: url.searchParams.get("project_id") || "",
      updatedAt: Date.now(),
    };
    try {
      window.localStorage.setItem(menuStorageKey(context), JSON.stringify(record));
    } catch (_error) {
      // 关键逻辑：无痕模式或浏览器限制可能禁用本地存储，此时只放弃记忆菜单，不能阻断本次导航。
    }
  }

  // menuURL 执行菜单地址，并保持调用方约定的输入、输出和错误边界。
  function menuURL(link, context, cached) {
    const url = new URL(link.href, window.location.href);
    if (url.origin !== window.location.origin) return url;
    if (!url.searchParams.has("project_id") && projectScopedMenuPaths.has(url.pathname)) {
      const currentProjectID = context?.dataset.menuProjectId || "";
      const cachedProjectID = cached?.path === url.pathname ? cached.projectId : "";
      const projectID = currentProjectID || cachedProjectID;
      if (projectID) url.searchParams.set("project_id", projectID);
    }
    return url;
  }

  // sameMenuPath 执行相关菜单，并保持调用方约定的输入、输出和错误边界。
  function sameMenuPath(left, right) {
    if (!left || !right || left.origin !== right.origin || left.pathname !== right.pathname) return false;
    const leftProjectID = left.searchParams.get("project_id");
    const rightProjectID = right.searchParams.get("project_id");
    return !leftProjectID || !rightProjectID || leftProjectID === rightProjectID;
  }

  // markSelectedMenu 执行相关菜单，并保持调用方约定的输入、输出和错误边界。
  function markSelectedMenu(context, link) {
    context.querySelectorAll("[data-persistent-menu]").forEach((item) => {
      const selected = item === link;
      item.classList.toggle("is-selected", selected);
      if (selected) item.setAttribute("aria-current", "page");
      else item.removeAttribute("aria-current");
    });
  }

  // initializeMenuPersistence 恢复当前用户最近选择的菜单与项目；缓存只用于补齐已授权项目，不替代服务端权限校验。
  function initializeMenuPersistence() {
    const context = menuContextElement();
    if (!context) return;
    const links = [...context.querySelectorAll("[data-persistent-menu]")];
    if (!links.length) return;

    const cached = readSelectedMenu(context);
    const currentURL = new URL(window.location.href);

    // 关键逻辑：旧版项目菜单链接可能缺少 project_id；先恢复最近一次已授权项目，避免服务端回退到其他默认项目。
    if (cached?.path === currentURL.pathname && !currentURL.searchParams.has("project_id") && cached.projectId) {
      const savedURL = new URL(cached.href, window.location.href);
      if (savedURL.searchParams.has("project_id")) {
        window.location.replace(`${savedURL.pathname}${savedURL.search}${savedURL.hash}`);
        return;
      }
    }

    const currentLink = links.find((link) => sameMenuPath(menuURL(link, context, cached), currentURL));
    if (currentLink) {
      const selectedURL = menuURL(currentLink, context, cached);
      currentLink.href = `${selectedURL.pathname}${selectedURL.search}${selectedURL.hash}`;
      markSelectedMenu(context, currentLink);
      writeSelectedMenu(context, selectedURL);
      return;
    }

    if (cached?.href) {
      const cachedURL = new URL(cached.href, window.location.href);
      const cachedLink = links.find((link) => sameMenuPath(menuURL(link, context, cached), cachedURL));
      if (cachedLink) markSelectedMenu(context, cachedLink);
    }
  }

  // persistProjectSelection 执行相关，并保持调用方约定的输入、输出和错误边界。
  function persistProjectSelection(select) {
    const context = menuContextElement();
    if (!context || !select?.value) return;
    const currentURL = new URL(window.location.href);
    currentURL.searchParams.set("project_id", select.value);
    const links = [...context.querySelectorAll("[data-persistent-menu]")];
    const currentLink = links.find((link) => sameMenuPath(menuURL(link, context, readSelectedMenu(context)), currentURL));
    if (currentLink) markSelectedMenu(context, currentLink);
    writeSelectedMenu(context, currentURL);
  }

  // renderNavProgress 把进度值写到顶部进度条，宽度过渡由 layout 内联样式负责。
  function renderNavProgress(value) {
    const bar = progressElement();
    if (!bar) return;
    bar.style.width = `${value}%`;
    bar.setAttribute("aria-hidden", value > 0 && value < 100 ? "false" : "true");
  }

  // startNavProgress 延迟显示顶部进度条：150ms 内完成的跳转不出现，避免闪烁；显示后缓慢爬升至 90% 等待新页。
  function startNavProgress(delay = 150) {
    if (state.progressActive || state.progressTimer !== null) return;
    state.progressTimer = window.setTimeout(() => {
      state.progressTimer = null;
      state.progressActive = true;
      state.progressValue = 12;
      progressElement()?.classList.add("is-active");
      renderNavProgress(state.progressValue);
      state.progressTrickle = window.setInterval(() => {
        state.progressValue = Math.min(90, state.progressValue + (90 - state.progressValue) * 0.12);
        renderNavProgress(state.progressValue);
      }, 240);
    }, delay);
  }

  // finishNavProgress 完成并淡出进度条；未显示时只取消待显示定时器。
  function finishNavProgress() {
    if (state.progressTimer !== null) {
      window.clearTimeout(state.progressTimer);
      state.progressTimer = null;
    }
    if (!state.progressActive) return;
    state.progressActive = false;
    if (state.progressTrickle !== null) {
      window.clearInterval(state.progressTrickle);
      state.progressTrickle = null;
    }
    renderNavProgress(100);
    window.setTimeout(() => {
      progressElement()?.classList.remove("is-active");
      state.progressValue = 0;
      renderNavProgress(0);
    }, 220);
  }

  // startLoadingAnimation 启动全屏 loading 的文案轮换与心率跳动；减少动态效果时保持静态。
  function startLoadingAnimation() {
    if (state.reducedMotion || state.loadingTextTimer !== null) return;
    const text = loadingElement()?.querySelector("[data-loading-text]");
    const bpm = loadingElement()?.querySelector("[data-loading-bpm]");
    if (text) {
      state.loadingTextTimer = window.setInterval(() => {
        text.classList.add("is-swapping");
        window.setTimeout(() => {
          state.loadingTextIndex = (state.loadingTextIndex + 1) % loadingTexts.length;
          text.textContent = loadingTexts[state.loadingTextIndex];
          text.classList.remove("is-swapping");
        }, 300);
      }, 1600);
    }
    if (bpm) {
      state.loadingBpmTimer = window.setInterval(() => {
        bpm.textContent = String(70 + Math.round(Math.random() * 6));
      }, 900);
    }
  }

  // stopLoadingAnimation 停止文案轮换与心率定时器，避免遮罩隐藏后空转。
  function stopLoadingAnimation() {
    if (state.loadingTextTimer !== null) window.clearInterval(state.loadingTextTimer);
    if (state.loadingBpmTimer !== null) window.clearInterval(state.loadingBpmTimer);
    state.loadingTextTimer = null;
    state.loadingBpmTimer = null;
  }

  // showLoading 显示医疗主题全屏 loading 并同步顶部进度条，页面切换点击链接时调用。
  function showLoading() {
    startNavProgress(0);
    const overlay = loadingElement();
    if (!overlay) return;
    overlay.classList.add("is-active");
    overlay.setAttribute("aria-hidden", "false");
    document.documentElement.classList.add("global-loading-active");
    startLoadingAnimation();
  }

  // hideLoading 淡出全屏 loading 并结束进度条，新页面 load 后调用。
  function hideLoading() {
    finishNavProgress();
    const overlay = loadingElement();
    if (!overlay) return;
    overlay.classList.remove("is-active");
    overlay.setAttribute("aria-hidden", "true");
    document.documentElement.classList.remove("global-loading-active");
    window.setTimeout(stopLoadingAnimation, state.reducedMotion ? 0 : 460);
  }

  // prefetchPage 在 hover/touch 时预取同源页面，点击时直接命中浏览器缓存；同一地址只预取一次。
  function prefetchPage(link) {
    if (!link?.href || link.hasAttribute("download") || link.target === "_blank") return;
    if (link.hasAttribute("data-drawer-open")) return;
    const connection = navigator.connection;
    if (connection?.saveData || /(^|-)2g$/.test(connection?.effectiveType || "")) return;
    let target = new URL(link.href, window.location.href);
    if (link.hasAttribute("data-persistent-menu")) {
      target = menuURL(link, menuContextElement(), readSelectedMenu(menuContextElement()));
    }
    if (target.origin !== window.location.origin) return;
    if (["/logout", "/login"].includes(target.pathname)) return;
    if (target.pathname.startsWith("/api/") || target.pathname.startsWith("/static/") || target.pathname.startsWith("/swagger")) return;
    if (["create", "edit"].includes(target.searchParams.get("form") || "")) return;
    if (target.pathname === window.location.pathname && target.search === window.location.search) return;
    const key = `${target.pathname}${target.search}`;
    if (state.prefetchedURLs.has(key) || state.prefetchedURLs.size >= 30) return;
    state.prefetchedURLs.add(key);
    const hint = document.createElement("link");
    hint.rel = "prefetch";
    hint.as = "document";
    hint.href = key;
    document.head.append(hint);
  }

  // removeToast 移除相关，并保持调用方约定的输入、输出和错误边界。
  function removeToast(toast) {
    if (!toast?.isConnected) return;
    if (window.gsap) {
      window.gsap.to(toast, {
        autoAlpha: 0,
        y: -8,
        duration: duration(0.18),
        ease: "power3.in",
        overwrite: true,
        onComplete: () => toast.remove(),
      });
    } else {
      toast.remove();
    }
  }

  // showToast 显示相关，并保持调用方约定的输入、输出和错误边界。
  function showToast(message, tone = "success") {
    const region = document.getElementById("global-toast-region");
    const text = String(message || "").trim();
    if (!region || !text) return;

    const toast = document.createElement("div");
    toast.className = `global-toast ${tone === "error" ? "is-error" : "is-success"}`;
    toast.setAttribute("role", tone === "error" ? "alert" : "status");

    const icon = document.createElement("i");
    icon.setAttribute("data-lucide", tone === "error" ? "circle-alert" : "circle-check");
    icon.setAttribute("aria-hidden", "true");

    const content = document.createElement("div");
    const title = document.createElement("strong");
    title.textContent = tone === "error" ? "操作失败" : "操作成功";
    const detail = document.createElement("span");
    detail.textContent = text;
    content.append(title, detail);

    const close = document.createElement("button");
    close.type = "button";
    close.className = "global-toast-close";
    close.setAttribute("aria-label", "关闭提示");
    close.innerHTML = '<i data-lucide="x" aria-hidden="true"></i>';
    close.addEventListener("click", () => removeToast(toast));

    toast.append(icon, content, close);
    region.append(toast);
    window.lucide?.createIcons();

    if (window.gsap) {
      window.gsap.fromTo(
        toast,
        { autoAlpha: 0, y: -10 },
        { autoAlpha: 1, y: 0, duration: duration(0.24), ease: "power4.out" },
      );
    }
    window.setTimeout(() => removeToast(toast), tone === "error" ? 5600 : 3600);
  }

  // initializeToastFromPage 执行相关页面，并保持调用方约定的输入、输出和错误边界。
  function initializeToastFromPage() {
    const url = new URL(window.location.href);
    const notice = url.searchParams.get("notice");
    const error = url.searchParams.get("error");
    if (notice) showToast(notice, "success");
    if (error) showToast(error, "error");
    if (notice || error) {
      url.searchParams.delete("notice");
      url.searchParams.delete("error");
      window.history.replaceState(window.history.state, "", url.pathname + url.search + url.hash);
    }

    if (!error) {
      const formError = document.querySelector("[data-drawer] .resource-form-error, [data-menu-dialog] .resource-form-error");
      if (formError?.textContent.trim()) showToast(formError.textContent.trim(), "error");
    }
  }

  // initializePortalClock 执行相关门户，并保持调用方约定的输入、输出和错误边界。
  function initializePortalClock() {
    const clock = document.querySelector(".portal-clock");
    if (!clock) return;

    // pad 执行相关，并保持调用方约定的输入、输出和错误边界。
    const pad = (value) => String(value).padStart(2, "0");
    // render 使用当前本地时间刷新门户时钟文本。
    const render = () => {
      const now = new Date();
      clock.textContent = `${now.getFullYear()}年${now.getMonth() + 1}月${now.getDate()}日 ${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
    };

    render();
    const delay = 1000 - (Date.now() % 1000);
    window.setTimeout(() => {
      render();
      window.setInterval(render, 1000);
    }, delay);
  }

  // accountMenuElements 执行账户菜单，并保持调用方约定的输入、输出和错误边界。
  function accountMenuElements() {
    return {
      trigger: document.querySelector("[data-account-menu-trigger]"),
      menu: document.querySelector("[data-account-menu]"),
    };
  }

  // setAccountMenuOpen 设置账户菜单打开，并保持调用方约定的输入、输出和错误边界。
  function setAccountMenuOpen(open, restoreFocus = false) {
    const { trigger, menu } = accountMenuElements();
    if (!trigger || !menu) return;
    menu.hidden = !open;
    trigger.setAttribute("aria-expanded", String(open));
    if (restoreFocus) trigger.focus();
  }

  // accountDialog 执行账户，并保持调用方约定的输入、输出和错误边界。
  function accountDialog(name) {
    return document.querySelector(`[data-account-dialog="${name}"]`);
  }

  // setAccountFormError 设置账户表单错误，并保持调用方约定的输入、输出和错误边界。
  function setAccountFormError(form, message) {
    const error = form?.querySelector("[data-account-form-error]");
    const text = error?.querySelector("[data-account-form-error-message]");
    if (!error || !text) return;
    text.textContent = String(message || "").trim();
    error.hidden = !text.textContent;
  }

  // setAccountFormPending 设置账户表单，并保持调用方约定的输入、输出和错误边界。
  function setAccountFormPending(form, pending) {
    form?.setAttribute("aria-busy", String(pending));
    const name = form?.dataset.accountForm;
    const submit = name ? document.querySelector(`[data-account-form-submit="${name}"]`) : null;
    if (submit) {
      submit.disabled = pending;
      submit.loading = pending;
    }
  }

  // openAccountDialog 打开账户，并保持调用方约定的输入、输出和错误边界。
  function openAccountDialog(name, invoker) {
    const dialog = accountDialog(name);
    if (!dialog) return;
    state.accountDialogInvoker = invoker || document.activeElement;
    setAccountMenuOpen(false);
    setAccountFormError(dialog.querySelector("[data-account-form]"), "");
    window.customElements.whenDefined("sl-dialog").then(() => dialog.show());
  }

  // closeAccountDialog 关闭账户，并保持调用方约定的输入、输出和错误边界。
  function closeAccountDialog(dialog) {
    if (!dialog) return;
    window.customElements.whenDefined("sl-dialog").then(() => dialog.hide());
  }

  // syncAccountProfile 同步账户个人资料，并保持调用方约定的输入、输出和错误边界。
  function syncAccountProfile(data, form) {
    const realName = String(data?.empName || "");
    const initial = String(data?.initial || realName.slice(0, 1) || "管");
    document.querySelectorAll("[data-account-user-name], [data-account-dialog-name], [data-account-menu-name]").forEach((element) => {
      element.textContent = realName;
    });
    document.querySelectorAll("[data-account-user-initial], [data-account-dialog-initial]").forEach((element) => {
      element.textContent = initial;
    });

    const values = {
      realName,
      phonenumber: String(data?.phonenumber || ""),
      email: String(data?.email || ""),
    };
    Object.entries(values).forEach(([name, value]) => {
      const input = form?.querySelector(`[name="${name}"]`);
      if (!input) return;
      input.value = value;
      input.defaultValue = value;
      input.setAttribute("value", value);
    });
  }

  // submitAccountForm 提交账户表单，并保持调用方约定的输入、输出和错误边界。
  async function submitAccountForm(form) {
    if (!form.reportValidity()) return;
    const values = new FormData(form);
    if (form.dataset.accountForm === "password") {
      if (values.get("newPassword") !== values.get("confirmPassword")) {
        setAccountFormError(form, "两次输入的新密码不一致");
        return;
      }
      if (values.get("newPassword") === values.get("currentPassword")) {
        setAccountFormError(form, "新密码不能与原密码相同");
        return;
      }
    }

    setAccountFormError(form, "");
    setAccountFormPending(form, true);
    try {
      const response = await fetch(form.action, {
        method: (form.method || "post").toUpperCase(),
        body: new URLSearchParams(values),
        credentials: "same-origin",
        headers: { Accept: "application/json" },
      });
      const raw = await response.text();
      let payload = {};
      try {
        payload = raw ? JSON.parse(raw) : {};
      } catch (_error) {
        payload = {};
      }
      if (!response.ok || Number(payload.code || response.status) >= 400) {
        const reason = payload.message || payload.msg || extractResponseError(raw, response.status);
        setAccountFormError(form, reason);
        showToast(reason, "error");
        return;
      }

      if (form.dataset.accountForm === "profile") syncAccountProfile(payload.data, form);
      const dialog = form.closest("[data-account-dialog]");
      closeAccountDialog(dialog);
      showToast(payload.message || "保存成功", "success");
    } catch (_error) {
      const reason = "网络连接异常，请稍后重试";
      setAccountFormError(form, reason);
      showToast(reason, "error");
    } finally {
      setAccountFormPending(form, false);
    }
  }

  // initializeAccountControls 执行相关账户，并保持调用方约定的输入、输出和错误边界。
  function initializeAccountControls() {
    document.querySelectorAll("[data-account-dialog]").forEach((dialog) => {
      dialog.addEventListener("sl-initial-focus", (event) => {
        const firstInput = dialog.querySelector("sl-input");
        if (!firstInput) return;
        event.preventDefault();
        firstInput.focus();
      });
      dialog.addEventListener("sl-after-hide", () => {
        const form = dialog.querySelector("[data-account-form]");
        setAccountFormError(form, "");
        form?.reset();
        state.accountDialogInvoker?.focus?.();
        state.accountDialogInvoker = null;
      });
    });
  }

  // animateDrawerEntrance 执行相关，并保持调用方约定的输入、输出和错误边界。
  function animateDrawerEntrance() {
    const backdrop = document.querySelector("[data-drawer-backdrop]");
    const drawer = backdrop?.querySelector("[data-drawer]");
    if (!backdrop || !drawer || !window.gsap) return;
    window.gsap.fromTo(
      backdrop,
      { autoAlpha: 0 },
      { autoAlpha: 1, duration: duration(0.2), ease: "power3.out" },
    );
    window.gsap.fromTo(
      drawer,
      { xPercent: 100 },
      { xPercent: 0, duration: duration(0.32), ease: "power4.out", clearProps: "transform" },
    );
  }

  // menuDialogElement 执行菜单，并保持调用方约定的输入、输出和错误边界。
  function menuDialogElement() {
    return document.querySelector("[data-menu-dialog]");
  }

  // initializeMenuDialog 初始化菜单编辑弹窗的焦点与关闭跳转，并过滤子组件冒泡产生的伪关闭事件。
  function initializeMenuDialog() {
    const dialog = menuDialogElement();
    if (!dialog) return;

    dialog.addEventListener("sl-initial-focus", (event) => {
      const firstInput = dialog.querySelector("sl-input");
      if (!firstInput) return;
      event.preventDefault();
      firstInput.focus();
    });

    dialog.addEventListener("sl-after-hide", (event) => {
      // 关键逻辑：sl-select 下拉层关闭时也会冒泡 sl-after-hide，只有事件源是弹窗本身时才执行页面跳转。
      if (event.target !== dialog) return;
      const destination = state.menuDialogDestination || dialog.dataset.closeUrl;
      state.menuDialogDestination = "";
      if (destination) window.location.assign(destination);
    });
  }

  // initializeTreeSelects 执行相关，并保持调用方约定的输入、输出和错误边界。
  function initializeTreeSelects(root = document) {
    root.querySelectorAll("[data-tree-select]:not([data-tree-select-ready])").forEach((field) => {
      field.dataset.treeSelectReady = "true";
      const dropdown = field.querySelector("sl-dropdown");
      const tree = field.querySelector("[data-tree-select-tree]");
      const input = field.querySelector("[data-tree-select-input]");
      const valueLabel = field.querySelector("[data-tree-select-value]");
      if (!dropdown || !tree || !input || !valueLabel) return;

      tree.addEventListener("sl-selection-change", (event) => {
        const selected = event.detail.selection?.[0];
        if (!selected) return;
        input.value = selected.dataset.treeValue || "";
        valueLabel.textContent = selected.dataset.treeLabel || selected.textContent.trim();
        field.classList.remove("is-invalid");
        input.dispatchEvent(new Event("change", { bubbles: true }));
        dropdown.hide();
      });
    });
  }

  // validateTreeSelects 校验相关，并保持调用方约定的输入、输出和错误边界。
  function validateTreeSelects(form) {
    const requiredFields = [...form.querySelectorAll("[data-tree-select][data-tree-required]")];
    const invalid = requiredFields.find((field) => !field.querySelector("[data-tree-select-input]")?.value.trim());
    requiredFields.forEach((field) => field.classList.toggle("is-invalid", field === invalid));
    if (!invalid) return true;
    invalid.querySelector("[data-tree-select-trigger]")?.focus();
    return false;
  }

  // closeMenuDialog 关闭菜单，并保持调用方约定的输入、输出和错误边界。
  function closeMenuDialog(destination) {
    const dialog = menuDialogElement();
    if (!dialog) return false;
    state.menuDialogDestination = destination || dialog.dataset.closeUrl || "";
    window.customElements.whenDefined("sl-dialog").then(() => dialog.hide());
    return true;
  }

  // closeDrawer 关闭相关，并保持调用方约定的输入、输出和错误边界。
  function closeDrawer(destination) {
    if (state.closingDrawer) return;
    const backdrop = document.querySelector("[data-drawer-backdrop]");
    const drawer = backdrop?.querySelector("[data-drawer]");
    if (!backdrop || !drawer) {
      if (destination) window.location.assign(destination);
      return;
    }
    state.closingDrawer = true;
    // navigate 执行相关，并保持调用方约定的输入、输出和错误边界。
    const navigate = () => {
      if (destination) window.location.assign(destination);
      else state.closingDrawer = false;
    };
    if (window.gsap) {
      window.gsap.to(backdrop, {
        autoAlpha: 0,
        duration: duration(0.2),
        ease: "power3.in",
        overwrite: true,
      });
      window.gsap.to(drawer, {
        xPercent: 100,
        duration: duration(0.26),
        ease: "power3.in",
        overwrite: true,
        onComplete: navigate,
      });
    } else {
      navigate();
    }
  }

  // setFormPending 设置表单，并保持调用方约定的输入、输出和错误边界。
  function setFormPending(form, pending) {
    form.setAttribute("aria-busy", String(pending));
    const scope = form.closest("[data-menu-dialog]") || form;
    scope.querySelectorAll('button[type="submit"], sl-button[type="submit"], [data-menu-dialog-submit]').forEach((button) => {
      button.disabled = pending;
      if (button.tagName === "SL-BUTTON") button.loading = pending;
      button.classList.toggle("is-saving", pending);
    });
  }

  // extractResponseError 执行相关响应错误，并保持调用方约定的输入、输出和错误边界。
  function extractResponseError(markup, status) {
    const text = String(markup || "").trim();
    if (!text) return `请求失败（${status}）`;
    if (text.startsWith("<!doctype") || text.startsWith("<html") || text.includes("<body")) {
      const parsed = new DOMParser().parseFromString(text, "text/html");
      const error = parsed.querySelector(".resource-form-error, .resource-alert.error, .resource-alert.warning");
      if (error?.textContent.trim()) return error.textContent.trim();
      return `请求失败（${status}）`;
    }
    return text.replace(/\s+/g, " ").slice(0, 240);
  }

  // setInlineFormError 设置相关表单错误，并保持调用方约定的输入、输出和错误边界。
  function setInlineFormError(form, message) {
    let error = form.querySelector(".resource-form-error");
    if (!error) {
      error = document.createElement("p");
      error.className = "resource-form-error";
      const actions = form.querySelector(".resource-form-actions");
      form.insertBefore(error, actions || null);
    }
    error.textContent = message;
  }

  // submitDrawerForm 提交相关表单，并保持调用方约定的输入、输出和错误边界。
  async function submitDrawerForm(form) {
    if (!validateTreeSelects(form)) return;
    setFormPending(form, true);
    try {
      const response = await fetch(form.action, {
        method: (form.method || "post").toUpperCase(),
        body: new URLSearchParams(new FormData(form)),
        credentials: "same-origin",
        headers: { Accept: "text/html" },
      });
      if (!response.ok) {
        const reason = extractResponseError(await response.text(), response.status);
        setInlineFormError(form, reason);
        showToast(reason, "error");
        setFormPending(form, false);
        return;
      }
      const destination = response.url || form.dataset.closeUrl || "/dashboard";
      if (!closeMenuDialog(destination)) closeDrawer(destination);
    } catch (_error) {
      const reason = "网络连接异常，请稍后重试";
      setInlineFormError(form, reason);
      showToast(reason, "error");
      setFormPending(form, false);
    }
  }

  // shouldNavigateWithProgress 执行相关，并保持调用方约定的输入、输出和错误边界。
  function shouldNavigateWithProgress(link, event) {
    if (!link?.href || link.hasAttribute("download") || link.target === "_blank") return false;
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0) return false;
    const target = new URL(link.href, window.location.href);
    if (target.origin !== window.location.origin) return false;
    // drawer 打开链接由 lit-drawer 局部加载，豁免全局遮罩。
    if (link.hasAttribute("data-drawer-open") || ["create", "edit"].includes(target.searchParams.get("form") || "")) return false;
    return !(target.pathname === window.location.pathname && target.search === window.location.search && target.hash);
  }

  // beginHtmxRequest 增加并发请求计数，并延迟显示顶部进度条，避免极短请求造成闪烁。
  function beginHtmxRequest() {
    state.htmxRequests += 1;
    startNavProgress(160);
  }

  // finishHtmxRequest 对同一请求只结算一次；全部并发请求完成后才结束进度条。
  function finishHtmxRequest(event) {
    const request = event?.detail?.xhr;
    if (request && state.finishedHtmxRequests.has(request)) return;
    if (request) state.finishedHtmxRequests.add(request);
    state.htmxRequests = Math.max(0, state.htmxRequests - 1);
    if (state.htmxRequests === 0) finishNavProgress();
  }

  document.addEventListener("DOMContentLoaded", () => {
    // 首帧遮罩已由 layout 渲染为激活态，这里接管文案轮换，load 后淡出。
    if (loadingElement()?.classList.contains("is-active")) startLoadingAnimation();
    animateDrawerEntrance();
    initializeAccountControls();
    initializeMenuDialog();
    initializeTreeSelects();
    initializeToastFromPage();
    initializePortalClock();
    initializeMenuPersistence();
  });

  window.addEventListener("load", hideLoading, { once: true });
  // bfcache 恢复时淡出离开前未结束的全屏 loading，避免回来还挂着。
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) hideLoading();
  });
  window.addEventListener("beforeunload", showLoading);

  // hover/touch/键盘聚焦即预取目标页，点击时少等一次往返。
  document.addEventListener("pointerover", (event) => prefetchPage(event.target.closest?.("a[href]")));
  document.addEventListener("touchstart", (event) => prefetchPage(event.target.closest?.("a[href]")), { passive: true });
  document.addEventListener("focusin", (event) => prefetchPage(event.target.closest?.("a[href]")));

  document.addEventListener("click", (event) => {
    const accountMenuTrigger = event.target.closest("[data-account-menu-trigger]");
    if (accountMenuTrigger) {
      event.preventDefault();
      const open = accountMenuTrigger.getAttribute("aria-expanded") !== "true";
      setAccountMenuOpen(open);
      return;
    }

    const accountDialogOpen = event.target.closest("[data-account-dialog-open]");
    if (accountDialogOpen) {
      event.preventDefault();
      openAccountDialog(accountDialogOpen.dataset.accountDialogOpen, accountDialogOpen);
      return;
    }

    const accountDialogClose = event.target.closest("[data-account-dialog-close]");
    if (accountDialogClose) {
      event.preventDefault();
      closeAccountDialog(accountDialogClose.closest("[data-account-dialog]"));
      return;
    }

    const accountFormSubmit = event.target.closest("[data-account-form-submit]");
    if (accountFormSubmit) {
      event.preventDefault();
      accountDialog(accountFormSubmit.dataset.accountFormSubmit)?.querySelector("form")?.requestSubmit();
      return;
    }

    if (!event.target.closest(".portal-account")) setAccountMenuOpen(false);

    const menuDialogSubmit = event.target.closest("[data-menu-dialog-submit]");
    if (menuDialogSubmit) {
      event.preventDefault();
      menuDialogSubmit.closest("[data-menu-dialog]")?.querySelector("form")?.requestSubmit();
      return;
    }

    const menuDialogClose = event.target.closest("[data-menu-dialog-close]");
    if (menuDialogClose) {
      event.preventDefault();
      closeMenuDialog(menuDialogClose.dataset.closeUrl);
      return;
    }

    const closeLink = event.target.closest("[data-drawer-close]");
    if (closeLink) {
      event.preventDefault();
      closeDrawer(closeLink.href || closeLink.dataset.closeUrl);
      return;
    }

    const addKnowledgeOption = event.target.closest("[data-knowledge-option-add]");
    if (addKnowledgeOption) {
      event.preventDefault();
      const form = addKnowledgeOption.closest("form");
      const body = form?.querySelector("[data-knowledge-options-body]");
      const template = form?.querySelector("[data-knowledge-option-template]");
      const row = template?.content?.firstElementChild?.cloneNode(true);
      if (body && row) {
        const order = row.querySelector('input[name="optionOrder"]');
        if (order) order.value = String(body.querySelectorAll("[data-knowledge-option-row]").length + 1);
        body.append(row);
        window.lucide?.createIcons();
        row.querySelector('input[name="optionText"]')?.focus();
      }
      return;
    }

    const removeKnowledgeOption = event.target.closest("[data-knowledge-option-remove]");
    if (removeKnowledgeOption) {
      event.preventDefault();
      removeKnowledgeOption.closest("[data-knowledge-option-row]")?.remove();
      return;
    }

    const backdrop = event.target.closest("[data-drawer-backdrop]");
    if (backdrop && event.target === backdrop) {
      closeDrawer(backdrop.dataset.closeUrl);
      return;
    }

    const persistentMenu = event.target.closest("[data-persistent-menu]");
    if (persistentMenu) {
      const context = menuContextElement();
      const selectedURL = menuURL(persistentMenu, context, readSelectedMenu(context));
      if (selectedURL.origin === window.location.origin) {
        persistentMenu.href = `${selectedURL.pathname}${selectedURL.search}${selectedURL.hash}`;
        markSelectedMenu(context, persistentMenu);
        writeSelectedMenu(context, selectedURL);
      }
    }

    const link = event.target.closest("a[href]");
    if (shouldNavigateWithProgress(link, event)) showLoading();
  });

  document.addEventListener("change", (event) => {
    const projectSelect = event.target.closest("[data-menu-project-select], select[name=project_id]");
    if (projectSelect) persistProjectSelection(projectSelect);
  });

  document.addEventListener("keydown", (event) => {
    const { trigger, menu } = accountMenuElements();
    const menuItems = menu ? [...menu.querySelectorAll('[role="menuitem"]')] : [];
    if (event.target === trigger && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
      event.preventDefault();
      setAccountMenuOpen(true);
      const target = event.key === "ArrowDown" ? menuItems[0] : menuItems[menuItems.length - 1];
      target?.focus();
      return;
    }
    if (menu?.contains(event.target) && ["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) {
      event.preventDefault();
      const current = menuItems.indexOf(event.target);
      let next = current;
      if (event.key === "ArrowDown") next = (current + 1) % menuItems.length;
      if (event.key === "ArrowUp") next = (current - 1 + menuItems.length) % menuItems.length;
      if (event.key === "Home") next = 0;
      if (event.key === "End") next = menuItems.length - 1;
      menuItems[next]?.focus();
      return;
    }
    if (event.key !== "Escape") return;
    if (trigger && menu && !menu.hidden) {
      setAccountMenuOpen(false, true);
      return;
    }
    const backdrop = document.querySelector("[data-drawer-backdrop]");
    if (backdrop) closeDrawer(backdrop.dataset.closeUrl);
  });

  document.addEventListener("submit", (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
    if (form.matches("[data-account-form]")) {
      event.preventDefault();
      submitAccountForm(form);
      return;
    }
    if (form.matches("[data-drawer-form]")) {
      event.preventDefault();
      submitDrawerForm(form);
      return;
    }
    showLoading();
  });

  document.addEventListener("htmx:beforeRequest", beginHtmxRequest);
  document.addEventListener("htmx:afterRequest", finishHtmxRequest);
  document.addEventListener("htmx:responseError", (event) => {
    finishHtmxRequest(event);
    showToast("数据加载失败，请稍后重试", "error");
  });

  window.EMISUI = { closeDrawer, closeMenuDialog, hideLoading, initializeTreeSelects, showLoading, showToast, validateTreeSelects };
})();
