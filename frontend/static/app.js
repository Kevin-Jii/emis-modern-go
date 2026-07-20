(() => {
  "use strict";

  const state = {
    closingDrawer: false,
    menuDialogDestination: "",
    finishedHtmxRequests: new WeakSet(),
    htmxLoadingTimer: null,
    htmxRequests: 0,
    pageReady: document.readyState === "complete",
    reducedMotion: window.matchMedia("(prefers-reduced-motion: reduce)").matches,
  };

  const menuStoragePrefix = "emis:selected-menu:";
  const projectScopedMenuPaths = new Set(["/project-menus", "/roles", "/departments"]);

  if (window.gsap?.matchMedia) {
    const media = window.gsap.matchMedia();
    media.add({ reduceMotion: "(prefers-reduced-motion: reduce)" }, (context) => {
      state.reducedMotion = Boolean(context.conditions.reduceMotion);
    });
  }

  const duration = (value) => (state.reducedMotion ? 0 : value);
  const loadingElement = () => document.getElementById("global-loading");

  function menuContextElement() {
    return document.querySelector("[data-menu-context]");
  }

  function menuStorageKey(context) {
    const userID = context?.dataset.menuUserId || "anonymous";
    return `${menuStoragePrefix}${userID}`;
  }

  function readSelectedMenu(context) {
    try {
      const value = window.localStorage.getItem(menuStorageKey(context));
      return value ? JSON.parse(value) : null;
    } catch (_error) {
      return null;
    }
  }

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
      // Private browsing and restricted storage should not block navigation.
    }
  }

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

  function sameMenuPath(left, right) {
    if (!left || !right || left.origin !== right.origin || left.pathname !== right.pathname) return false;
    const leftProjectID = left.searchParams.get("project_id");
    const rightProjectID = right.searchParams.get("project_id");
    return !leftProjectID || !rightProjectID || leftProjectID === rightProjectID;
  }

  function markSelectedMenu(context, link) {
    context.querySelectorAll("[data-persistent-menu]").forEach((item) => {
      const selected = item === link;
      item.classList.toggle("is-selected", selected);
      if (selected) item.setAttribute("aria-current", "page");
      else item.removeAttribute("aria-current");
    });
  }

  function initializeMenuPersistence() {
    const context = menuContextElement();
    if (!context) return;
    const links = [...context.querySelectorAll("[data-persistent-menu]")];
    if (!links.length) return;

    const cached = readSelectedMenu(context);
    const currentURL = new URL(window.location.href);

    // Project-scoped menu links historically omit project_id. Restore the
    // last authorized project before the server falls back to the first one.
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

  function showLoading() {
    const loading = loadingElement();
    if (!loading) return;
    loading.setAttribute("aria-hidden", "false");
    document.documentElement.classList.add("global-loading-active");
    if (window.gsap) {
      window.gsap.killTweensOf(loading);
      window.gsap.set(loading, { autoAlpha: 1 });
    } else {
      loading.style.visibility = "visible";
      loading.style.opacity = "1";
    }
  }

  function hideLoading() {
    const loading = loadingElement();
    if (!loading) return;
    const complete = () => {
      loading.setAttribute("aria-hidden", "true");
      document.documentElement.classList.remove("global-loading-active");
    };
    if (window.gsap) {
      window.gsap.to(loading, {
        autoAlpha: 0,
        duration: duration(0.22),
        ease: "power3.out",
        overwrite: true,
        onComplete: complete,
      });
    } else {
      loading.style.visibility = "hidden";
      loading.style.opacity = "0";
      complete();
    }
  }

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

  function initializePortalClock() {
    const clock = document.querySelector(".portal-clock");
    if (!clock) return;

    const pad = (value) => String(value).padStart(2, "0");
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

  function menuDialogElement() {
    return document.querySelector("[data-menu-dialog]");
  }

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
      // sl-select also emits a bubbling sl-after-hide when its popup closes.
      if (event.target !== dialog) return;
      const destination = state.menuDialogDestination || dialog.dataset.closeUrl;
      state.menuDialogDestination = "";
      if (destination) window.location.assign(destination);
    });
  }

  function initializeTreeSelects() {
    document.querySelectorAll("[data-tree-select]").forEach((field) => {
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

  function validateTreeSelects(form) {
    const requiredFields = [...form.querySelectorAll("[data-tree-select][data-tree-required]")];
    const invalid = requiredFields.find((field) => !field.querySelector("[data-tree-select-input]")?.value.trim());
    requiredFields.forEach((field) => field.classList.toggle("is-invalid", field === invalid));
    if (!invalid) return true;
    invalid.querySelector("[data-tree-select-trigger]")?.focus();
    return false;
  }

  function closeMenuDialog(destination) {
    const dialog = menuDialogElement();
    if (!dialog) return false;
    state.menuDialogDestination = destination || dialog.dataset.closeUrl || "";
    window.customElements.whenDefined("sl-dialog").then(() => dialog.hide());
    return true;
  }

  function closeDrawer(destination) {
    if (state.closingDrawer) return;
    const backdrop = document.querySelector("[data-drawer-backdrop]");
    const drawer = backdrop?.querySelector("[data-drawer]");
    if (!backdrop || !drawer) {
      if (destination) window.location.assign(destination);
      return;
    }
    state.closingDrawer = true;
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

  function setFormPending(form, pending) {
    form.setAttribute("aria-busy", String(pending));
    const scope = form.closest("[data-menu-dialog]") || form;
    scope.querySelectorAll('button[type="submit"], sl-button[type="submit"], [data-menu-dialog-submit]').forEach((button) => {
      button.disabled = pending;
      if (button.tagName === "SL-BUTTON") button.loading = pending;
      button.classList.toggle("is-saving", pending);
    });
  }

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

  async function submitDrawerForm(form) {
    if (!validateTreeSelects(form)) return;
    setFormPending(form, true);
    showLoading();
    try {
      const response = await fetch(form.action, {
        method: (form.method || "post").toUpperCase(),
        body: new URLSearchParams(new FormData(form)),
        credentials: "same-origin",
        headers: { Accept: "text/html" },
      });
      if (!response.ok) {
        const reason = extractResponseError(await response.text(), response.status);
        hideLoading();
        setInlineFormError(form, reason);
        showToast(reason, "error");
        setFormPending(form, false);
        return;
      }
      hideLoading();
      const destination = response.url || form.dataset.closeUrl || "/dashboard";
      if (!closeMenuDialog(destination)) closeDrawer(destination);
    } catch (_error) {
      const reason = "网络连接异常，请稍后重试";
      hideLoading();
      setInlineFormError(form, reason);
      showToast(reason, "error");
      setFormPending(form, false);
    }
  }

  function shouldShowLoadingForLink(link, event) {
    if (!link?.href || link.hasAttribute("download") || link.target === "_blank") return false;
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0) return false;
    const target = new URL(link.href, window.location.href);
    if (target.origin !== window.location.origin) return false;
    return !(target.pathname === window.location.pathname && target.search === window.location.search && target.hash);
  }

  function beginHtmxRequest() {
    state.htmxRequests += 1;
    if (state.htmxLoadingTimer !== null) return;
    state.htmxLoadingTimer = window.setTimeout(() => {
      state.htmxLoadingTimer = null;
      if (state.htmxRequests > 0) showLoading();
    }, 160);
  }

  function finishHtmxRequest(event) {
    const request = event?.detail?.xhr;
    if (request && state.finishedHtmxRequests.has(request)) return;
    if (request) state.finishedHtmxRequests.add(request);
    state.htmxRequests = Math.max(0, state.htmxRequests - 1);
    if (state.htmxRequests > 0) return;
    if (state.htmxLoadingTimer !== null) {
      window.clearTimeout(state.htmxLoadingTimer);
      state.htmxLoadingTimer = null;
    }
    if (state.pageReady) hideLoading();
  }

  document.addEventListener("DOMContentLoaded", () => {
    animateDrawerEntrance();
    initializeMenuDialog();
    initializeTreeSelects();
    initializeToastFromPage();
    initializePortalClock();
    initializeMenuPersistence();
    if (document.readyState === "complete") hideLoading();
  });

  window.addEventListener("load", () => {
    state.pageReady = true;
    hideLoading();
  }, { once: true });
  window.addEventListener("pageshow", () => {
    state.pageReady = true;
    hideLoading();
  });
  window.addEventListener("beforeunload", () => {
    state.pageReady = false;
    showLoading();
  });

  document.addEventListener("click", (event) => {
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
    if (shouldShowLoadingForLink(link, event)) showLoading();
  });

  document.addEventListener("change", (event) => {
    const projectSelect = event.target.closest("[data-menu-project-select], select[name=project_id]");
    if (projectSelect) persistProjectSelection(projectSelect);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") return;
    const backdrop = document.querySelector("[data-drawer-backdrop]");
    if (backdrop) closeDrawer(backdrop.dataset.closeUrl);
  });

  document.addEventListener("submit", (event) => {
    const form = event.target;
    if (!(form instanceof HTMLFormElement)) return;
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

  window.EMISUI = { closeDrawer, closeMenuDialog, hideLoading, showLoading, showToast };
})();
