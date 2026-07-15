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

  if (window.gsap?.matchMedia) {
    const media = window.gsap.matchMedia();
    media.add({ reduceMotion: "(prefers-reduced-motion: reduce)" }, (context) => {
      state.reducedMotion = Boolean(context.conditions.reduceMotion);
    });
  }

  const duration = (value) => (state.reducedMotion ? 0 : value);
  const loadingElement = () => document.getElementById("global-loading");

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
    initializeToastFromPage();
    initializePortalClock();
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
      document.getElementById("project-menu-form")?.requestSubmit();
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

    const link = event.target.closest("a[href]");
    if (shouldShowLoadingForLink(link, event)) showLoading();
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
