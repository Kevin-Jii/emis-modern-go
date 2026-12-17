/**
 * 文件名称：lit-drawer.js
 * 功能说明：以 Web Component（Lit 风格、原生 customElements）局部化管理端 drawer/dialog：
 * 拦截 ?form=create|edit 打开链接，fetch 目标页并提取 drawer 片段注入当前页，
 * 关闭/保存均本地完成，不整页跳转、不触发全局 loading 遮罩。
 * 说明：现有 shoelace.js 为 esbuild 打包产物，未导出 Lit 的 LitElement/html，
 * 故用原生 customElements 实现同等组件，避免新增 CDN 依赖；light DOM 复用现有 CSS。
 * 无 JS 时原链接照常整页打开（渐进增强）；fetch 失败回退整页跳转。
 */
(() => {
  "use strict";

  const OPEN_FORM_MODES = new Set(["create", "edit"]);
  const FRAGMENT_SELECTOR = "[data-drawer-backdrop], sl-dialog[data-menu-dialog]";

  // isDrawerOpenLink 判断链接是否为 drawer 打开链接（form=create|edit 或显式标记）。
  function isDrawerOpenLink(link, event) {
    if (!link?.href || link.hasAttribute("download") || link.target === "_blank") return false;
    if (link.hasAttribute("data-drawer-close") || link.hasAttribute("data-menu-dialog-close")) return false;
    if (event && (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button > 0)) return false;
    const target = new URL(link.href, window.location.href);
    if (target.origin !== window.location.origin) return false;
    if (link.hasAttribute("data-drawer-open")) return true;
    return OPEN_FORM_MODES.has(target.searchParams.get("form") || "");
  }

  // listURLFromDrawerURL 由 drawer 地址推导列表地址（去掉 form/id 参数）。
  function listURLFromDrawerURL(url) {
    const target = new URL(url, window.location.href);
    target.searchParams.delete("form");
    target.searchParams.delete("id");
    return `${target.pathname}${target.search}${target.hash}`;
  }

  class EmisLitDrawer extends HTMLElement {
    constructor() {
      super();
      this.abortController = null;
      this.invoker = null;
      this.listURL = "";
      this.drawerURL = "";
      this.closing = false;
    }

    connectedCallback() {
      document.addEventListener("click", this.onClick, true);
      document.addEventListener("submit", this.onSubmit, true);
      document.addEventListener("keydown", this.onKeydown, true);
      window.addEventListener("popstate", this.onPopstate);
      // 直达 ?form= 地址时服务端已渲染 drawer：接管它，关闭改为本地移除。
      const existing = document.querySelector(FRAGMENT_SELECTOR);
      if (existing && !this.contains(existing)) {
        this.listURL = existing.dataset.closeUrl || listURLFromDrawerURL(window.location.href);
        this.drawerURL = `${window.location.pathname}${window.location.search}`;
        this.append(existing);
        this.afterInject(existing);
      }
    }

    disconnectedCallback() {
      document.removeEventListener("click", this.onClick, true);
      document.removeEventListener("submit", this.onSubmit, true);
      document.removeEventListener("keydown", this.onKeydown, true);
      window.removeEventListener("popstate", this.onPopstate);
    }

    onClick = (event) => {
      const closeLink = event.target.closest("[data-drawer-close], [data-menu-dialog-close]");
      if (closeLink && this.contains(closeLink)) {
        event.preventDefault();
        event.stopPropagation();
        this.close(closeLink.dataset.closeUrl || closeLink.href);
        return;
      }
      const backdrop = event.target.closest("[data-drawer-backdrop]");
      if (backdrop && event.target === backdrop && this.contains(backdrop)) {
        event.preventDefault();
        event.stopPropagation();
        this.close(backdrop.dataset.closeUrl);
        return;
      }
      const link = event.target.closest("a[href]");
      if (!isDrawerOpenLink(link, event)) return;
      event.preventDefault();
      event.stopPropagation();
      this.open(link.href, link);
    };

    onKeydown = (event) => {
      if (event.key !== "Escape" || !this.firstElementChild) return;
      // sl-select 等子组件下拉展开时先让其自行关闭。
      if (event.target.closest("sl-select[open], sl-dropdown[open]")) return;
      event.preventDefault();
      event.stopPropagation();
      this.close();
    };

    onPopstate = (event) => {
      const drawerURL = event.state?.emisDrawer || "";
      if (drawerURL && drawerURL !== this.drawerURL) {
        this.open(new URL(drawerURL, window.location.href).href, null, { push: false });
      } else if (!drawerURL && this.firstElementChild) {
        this.removeFragment();
      }
    };

    onSubmit = (event) => {
      const form = event.target;
      if (!(form instanceof HTMLFormElement) || !form.matches("[data-drawer-form]")) return;
      if (!this.contains(form)) return;
      event.preventDefault();
      event.stopPropagation();
      this.submitForm(form);
    };

    // showSkeleton 立即呈现 drawer 骨架，加载反馈只发生在 drawer 内。
    showSkeleton() {
      this.innerHTML = `
        <div class="resource-drawer-backdrop" data-drawer-backdrop data-lit-drawer-skeleton aria-busy="true">
          <aside class="resource-drawer" data-drawer role="dialog" aria-modal="true" aria-label="加载中">
            <div class="lit-drawer-skeleton" aria-hidden="true">
              <span style="width:38%"></span><span style="width:72%"></span>
              <span style="width:100%"></span><span style="width:100%"></span>
              <span style="width:64%"></span><span style="width:100%"></span>
            </div>
          </aside>
        </div>`;
      const style = document.createElement("style");
      style.textContent = `
        .lit-drawer-skeleton{display:flex;flex-direction:column;gap:18px;padding-top:8px}
        .lit-drawer-skeleton span{display:block;height:18px;border-radius:6px;
          background:linear-gradient(90deg,rgba(255,255,255,.06),rgba(255,255,255,.14),rgba(255,255,255,.06));
          background-size:200% 100%;animation:lit-drawer-pulse 1.1s ease-in-out infinite}
        .lit-drawer-skeleton span:first-child{height:26px}
        @keyframes lit-drawer-pulse{to{background-position:-200% 0}}
        @media (prefers-reduced-motion:reduce){.lit-drawer-skeleton span{animation:none}}`;
      this.firstElementChild.append(style);
      this.animateEntrance();
    }

    animateEntrance() {
      const backdrop = this.querySelector("[data-drawer-backdrop]");
      const drawer = backdrop?.querySelector("[data-drawer]");
      if (!backdrop || !drawer || !window.gsap) return;
      const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      window.gsap.fromTo(backdrop, { autoAlpha: 0 }, { autoAlpha: 1, duration: reduced ? 0 : 0.18, ease: "power3.out" });
      window.gsap.fromTo(drawer, { xPercent: 100 }, { xPercent: 0, duration: reduced ? 0 : 0.28, ease: "power4.out", clearProps: "transform" });
    }

    // open 拉取目标页 drawer 片段并注入；失败回退整页跳转。
    async open(url, invoker, options = {}) {
      const target = new URL(url, window.location.href);
      this.invoker = invoker || this.invoker;
      this.listURL = listURLFromDrawerURL(target.href);
      this.drawerURL = `${target.pathname}${target.search}`;
      this.abortController?.abort();
      this.abortController = new AbortController();
      const { signal } = this.abortController;
      this.showSkeleton();
      try {
        const response = await fetch(target.href, {
          credentials: "same-origin",
          headers: { Accept: "text/html", "X-Requested-With": "emis-lit-drawer" },
          signal,
        });
        if (!response.ok) throw new Error(`drawer fetch ${response.status}`);
        const parsed = new DOMParser().parseFromString(await response.text(), "text/html");
        const fragment = parsed.querySelector(FRAGMENT_SELECTOR);
        if (!fragment) throw new Error("drawer fragment not found");
        this.replaceChildren(document.importNode(fragment, true));
        this.listURL = this.firstElementChild.dataset.closeUrl || this.listURL;
        if (options.push !== false) {
          window.history.pushState({ emisDrawer: this.drawerURL }, "", this.drawerURL);
        }
        this.afterInject(this.firstElementChild);
      } catch (error) {
        if (error?.name === "AbortError") return;
        window.location.assign(target.href);
      }
    }

    // afterInject 注入后初始化图标/Alpine/tree-select 并聚焦首个字段。
    afterInject(fragment) {
      window.lucide?.createIcons();
      if (window.Alpine?.initTree) window.Alpine.initTree(fragment);
      window.EMISUI?.initializeTreeSelects?.(fragment);
      if (fragment.matches("sl-dialog")) {
        fragment.removeAttribute("open");
        fragment.addEventListener("sl-after-hide", (event) => {
          if (event.target === fragment) this.finishClose(fragment.dataset.closeUrl);
        });
        window.customElements.whenDefined("sl-dialog").then(() => fragment.show?.());
      } else {
        this.animateEntrance();
      }
      const firstField = fragment.querySelector(
        "[autofocus], input:not([type=hidden]), textarea, select, sl-input, sl-select",
      );
      window.setTimeout(() => firstField?.focus?.(), 60);
    }

    // removeFragment 本地移除 drawer 并恢复触发元素焦点。
    removeFragment() {
      this.abortController?.abort();
      this.replaceChildren();
      this.drawerURL = "";
      this.closing = false;
      this.invoker?.focus?.();
      this.invoker = null;
    }

    // finishClose 关闭动画/弹窗隐藏后清理并回写列表 URL。
    finishClose(destination) {
      const listURL = destination || this.listURL;
      this.removeFragment();
      if (listURL && `${window.location.pathname}${window.location.search}` !== listURL) {
        window.history.pushState({ emisDrawer: "" }, "", listURL);
      }
    }

    // close 本地关闭 drawer（不整页跳转），URL 回到列表地址。
    close(destination) {
      if (this.closing || !this.firstElementChild) return;
      const fragment = this.firstElementChild;
      if (fragment.matches("sl-dialog")) {
        this.closing = true;
        fragment.hide?.();
        // sl-after-hide 未触发时兜底清理。
        window.setTimeout(() => { if (this.contains(fragment)) this.finishClose(destination); }, 400);
        return;
      }
      const backdrop = fragment;
      const drawer = backdrop.querySelector("[data-drawer]");
      if (window.gsap && drawer && !backdrop.hasAttribute("data-lit-drawer-skeleton")) {
        this.closing = true;
        const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
        window.gsap.to(backdrop, { autoAlpha: 0, duration: reduced ? 0 : 0.16, ease: "power3.in", overwrite: true });
        window.gsap.to(drawer, {
          xPercent: 100, duration: reduced ? 0 : 0.22, ease: "power3.in", overwrite: true,
          onComplete: () => this.finishClose(destination),
        });
      } else {
        this.finishClose(destination);
      }
    }

    // refreshList 保存成功后局部刷新列表主区域，失败则整页回列表。
    async refreshList(listURL) {
      try {
        const response = await fetch(listURL, {
          credentials: "same-origin",
          headers: { Accept: "text/html", "X-Requested-With": "emis-lit-drawer" },
        });
        if (!response.ok) throw new Error(`list fetch ${response.status}`);
        const parsed = new DOMParser().parseFromString(await response.text(), "text/html");
        const nextMain = parsed.querySelector(".resource-main");
        const currentMain = document.querySelector(".resource-main");
        if (!nextMain || !currentMain) throw new Error("list region not found");
        currentMain.replaceChildren(...[...nextMain.childNodes].map((node) => document.importNode(node, true)));
        window.lucide?.createIcons();
        if (window.Alpine?.initTree) window.Alpine.initTree(currentMain);
      } catch (_error) {
        window.location.assign(listURL);
      }
    }

    setFormPending(form, pending) {
      form.setAttribute("aria-busy", String(pending));
      form.querySelectorAll('button[type="submit"], sl-button[type="submit"]').forEach((button) => {
        button.disabled = pending;
        if (button.tagName === "SL-BUTTON") button.loading = pending;
        button.classList.toggle("is-saving", pending);
      });
    }

    setFormError(form, message) {
      let error = form.querySelector(".resource-form-error");
      if (!error) {
        error = document.createElement("p");
        error.className = "resource-form-error";
        form.insertBefore(error, form.querySelector(".resource-form-actions"));
      }
      error.textContent = message;
    }

    // submitForm fetch 提交 drawer 表单：成功局部刷新列表并关闭，失败在表单内报错。
    async submitForm(form) {
      if (window.EMISUI?.validateTreeSelects && !window.EMISUI.validateTreeSelects(form)) return;
      this.setFormPending(form, true);
      const listURL = form.dataset.closeUrl || this.listURL || listURLFromDrawerURL(window.location.href);
      try {
        const response = await fetch(form.action, {
          method: (form.method || "post").toUpperCase(),
          body: new URLSearchParams(new FormData(form)),
          credentials: "same-origin",
          headers: { Accept: "text/html", "X-Requested-With": "emis-lit-drawer" },
        });
        if (!response.ok) {
          const markup = await response.text();
          const parsed = new DOMParser().parseFromString(markup, "text/html");
          const reason = parsed.querySelector(".resource-form-error, .resource-alert.error")?.textContent.trim()
            || `请求失败（${response.status}）`;
          this.setFormError(form, reason);
          window.EMISUI?.showToast?.(reason, "error");
          this.setFormPending(form, false);
          return;
        }
        const destination = response.url ? new URL(response.url).pathname + new URL(response.url).search : listURL;
        this.finishClose(destination);
        window.EMISUI?.showToast?.("保存成功", "success");
        await this.refreshList(destination);
      } catch (_error) {
        const reason = "网络连接异常，请稍后重试";
        this.setFormError(form, reason);
        window.EMISUI?.showToast?.(reason, "error");
        this.setFormPending(form, false);
      }
    }
  }

  if (!window.customElements.get("emis-lit-drawer")) {
    window.customElements.define("emis-lit-drawer", EmisLitDrawer);
  }
  window.EmisLitDrawer = { isDrawerOpenLink, listURLFromDrawerURL };

  const mount = () => {
    if (!document.querySelector("emis-lit-drawer")) {
      document.body.append(document.createElement("emis-lit-drawer"));
    }
  };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", mount, { once: true });
  } else {
    mount();
  }
})();
