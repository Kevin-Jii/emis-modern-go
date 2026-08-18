/**
 * 文件名称：application-settings.js
 * 功能说明：实现项目级工作台应用和应用菜单的配置交互。
 */
(() => {
  "use strict";

  const keyPattern = /^[a-z][a-z0-9-]{1,63}$/;
  const codePattern = /^[A-Z][A-Z0-9_]{1,63}$/;
  const colorPattern = /^#[0-9a-f]{6}$/i;
  const iconAliases = {
    "data-analysis": "chart-no-axes-combined",
    document: "file-text",
    "first-aid-kit": "briefcase-medical",
    setting: "settings",
    "user-filled": "user-round",
  };

  function boolAttribute(element, name) {
    return element.dataset[name] === "true";
  }

  function iconElement(name, size = 17) {
    const icon = document.createElement("i");
    icon.dataset.lucide = iconAliases[name] || name || "layout-grid";
    icon.setAttribute("width", String(size));
    icon.setAttribute("height", String(size));
    icon.setAttribute("aria-hidden", "true");
    return icon;
  }

  function actionButton(icon, label, tone = "default") {
    const button = document.createElement("button");
    button.type = "button";
    button.className = `resource-icon-button${tone === "danger" ? " danger" : ""}`;
    button.title = label;
    button.setAttribute("aria-label", label);
    button.append(iconElement(icon, 16));
    return button;
  }

  function statusElement(enabled) {
    const status = document.createElement("span");
    status.className = `resource-status${enabled ? " success" : ""}`;
    status.append(document.createElement("i"), document.createTextNode(enabled ? "启用" : "停用"));
    return status;
  }

  function textCell(value, className = "") {
    const cell = document.createElement("td");
    if (className) cell.className = className;
    cell.textContent = value === null || value === undefined || value === "" ? "—" : String(value);
    return cell;
  }

  class EmisApplicationSettings extends HTMLElement {
    connectedCallback() {
      if (this.initialized) return;
      this.initialized = true;
      this.projectId = Number(this.dataset.projectId || 0);
      this.canCreate = boolAttribute(this, "canCreate");
      this.canUpdate = boolAttribute(this, "canUpdate");
      this.canDelete = boolAttribute(this, "canDelete");
      this.applications = [];
      this.applicationFilter = "";
      this.applicationCatalog = [];
      this.selectedCatalogItem = null;
      this.catalogRequestSequence = 0;
      this.catalogSearchTimer = 0;
      this.selectedApplicationId = 0;
      this.applicationDialog = this.querySelector("[data-application-dialog]");
      this.menuDialog = this.querySelector("[data-menu-dialog]");
      this.applicationForm = this.querySelector("[data-application-form]");
      this.menuForm = this.querySelector("[data-menu-form]");
      this.bindEvents();
      void this.load();
    }

    bindEvents() {
      this.querySelector("[data-application-refresh]")?.addEventListener("click", () => void this.load());
      this.querySelector("[data-application-create]")?.addEventListener("click", (event) => this.openCreateApplication(event.currentTarget));
      this.querySelector("[data-application-filter]")?.addEventListener("input", (event) => {
        this.applicationFilter = String(event.currentTarget.value || "").trim().toLocaleLowerCase("zh-CN");
        this.render();
      });
      this.querySelector("[data-application-library-search]")?.addEventListener("input", () => {
        window.clearTimeout(this.catalogSearchTimer);
        this.catalogSearchTimer = window.setTimeout(() => void this.loadApplicationCatalog(), 220);
      });
      this.querySelector("[data-application-library-search]")?.addEventListener("keydown", (event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          window.clearTimeout(this.catalogSearchTimer);
          void this.loadApplicationCatalog();
        }
      });
      this.querySelector("[data-application-library-clear]")?.addEventListener("click", () => this.clearCatalogSelection(true));
      this.applicationForm?.elements.copyMenus?.addEventListener("change", () => this.syncCopyMenuOption());
      this.applicationForm?.addEventListener("submit", (event) => {
        event.preventDefault();
        void this.saveApplication();
      });
      this.menuForm?.addEventListener("submit", (event) => {
        event.preventDefault();
        void this.saveMenu();
      });
      this.querySelectorAll("[data-dialog-close]").forEach((button) => {
        button.addEventListener("click", () => button.closest("dialog")?.close());
      });
      [this.applicationDialog, this.menuDialog].forEach((dialog) => {
        dialog?.addEventListener("click", (event) => {
          const bounds = dialog.getBoundingClientRect();
          const inside = event.clientX >= bounds.left && event.clientX <= bounds.right && event.clientY >= bounds.top && event.clientY <= bounds.bottom;
          if (!inside) dialog.close();
        });
        dialog?.addEventListener("close", () => {
          dialog.querySelector("[data-form-error]")?.setAttribute("hidden", "");
          dialog._invoker?.focus?.();
          dialog._invoker = null;
        });
      });
      this.menuForm?.elements.nodeType?.addEventListener("change", () => this.syncMenuNodeType());
      this.querySelector("[data-button-permission-add]")?.addEventListener("click", () => this.addButtonPermission());
      this.bindColorInputs("color", "colorText");
      this.bindColorInputs("softColor", "softColorText");
    }

    bindColorInputs(colorName, textName) {
      const color = this.applicationForm?.elements[colorName];
      const text = this.applicationForm?.elements[textName];
      color?.addEventListener("input", () => {
        text.value = color.value.toUpperCase();
      });
      text?.addEventListener("input", () => {
        if (colorPattern.test(text.value)) color.value = text.value;
      });
    }

    get apiBase() {
      return `/api/v1/projects/${this.projectId}/application-center`;
    }

    get selectedApplication() {
      return this.applications.find((application) => application.applicationId === this.selectedApplicationId) || null;
    }

    // filteredApplications 按当前项目内应用和菜单的可见字段筛选，不读取其他项目数据。
    get filteredApplications() {
      if (!this.applicationFilter) return this.applications;
      return this.applications.filter((application) => {
        const menus = (application.menus || []).map((menu) => `${menu.title || ""} ${menu.path || ""}`).join(" ");
        const searchable = [
          application.name, application.shortName, application.applicationKey, application.description, menus,
        ].map((value) => String(value || "").toLocaleLowerCase("zh-CN")).join(" ");
        return searchable.includes(this.applicationFilter);
      });
    }

    async request(path, options = {}) {
      const headers = { Accept: "application/json", ...(options.headers || {}) };
      if (options.body) headers["Content-Type"] = "application/json";
      const response = await fetch(`${this.apiBase}${path}`, {
        credentials: "same-origin",
        ...options,
        headers,
      });
      const raw = await response.text();
      let payload = {};
      try {
        payload = raw ? JSON.parse(raw) : {};
      } catch (_error) {
        payload = {};
      }
      if (!response.ok || Number(payload.code || response.status) >= 400) {
        throw new Error(payload.message || `请求失败（${response.status}）`);
      }
      return payload.data;
    }

    async load(preferredApplicationId = this.selectedApplicationId) {
      this.setWorkspaceBusy(true);
      this.showAlert("");
      try {
        const rows = await this.request("/applications");
        this.applications = Array.isArray(rows) ? rows : [];
        this.applications.sort((left, right) => left.orderNum - right.orderNum || left.applicationId - right.applicationId);
        const selectedExists = this.applications.some((application) => application.applicationId === preferredApplicationId);
        this.selectedApplicationId = selectedExists ? preferredApplicationId : (this.applications[0]?.applicationId || 0);
        this.render();
      } catch (error) {
        this.showAlert(error instanceof Error ? error.message : "应用配置加载失败");
        this.renderLoadFailure();
      } finally {
        this.setWorkspaceBusy(false);
      }
    }

    setWorkspaceBusy(busy) {
      this.querySelector("[data-application-workspace]")?.setAttribute("aria-busy", String(busy));
      const refresh = this.querySelector("[data-application-refresh]");
      if (refresh) {
        refresh.disabled = busy;
        refresh.classList.toggle("is-loading", busy);
      }
    }

    showAlert(message) {
      const alert = this.querySelector("[data-application-alert]");
      if (!alert) return;
      const text = String(message || "").trim();
      alert.hidden = !text;
      alert.className = "resource-alert application-settings-alert error";
      alert.textContent = text;
    }

    toast(message, tone = "success") {
      window.EMISUI?.showToast?.(message, tone);
    }

    render() {
      const rows = this.filteredApplications;
      if (!rows.some((application) => application.applicationId === this.selectedApplicationId)) {
        this.selectedApplicationId = rows[0]?.applicationId || 0;
      }
      this.renderApplicationList(rows);
      this.renderApplicationDetail();
      const count = this.querySelector("[data-application-count]");
      if (count) {
        count.textContent = this.applicationFilter
          ? `筛选到 ${rows.length} / ${this.applications.length} 个应用`
          : `${this.applications.length} 个应用`;
      }
      window.lucide?.createIcons();
    }

    renderLoadFailure() {
      const list = this.querySelector("[data-application-list]");
      const detail = this.querySelector("[data-application-detail]");
      if (list) list.replaceChildren();
      if (detail) {
        detail.replaceChildren(this.emptyState("circle-alert", "配置暂时不可用", "请刷新后重试"));
      }
      const count = this.querySelector("[data-application-count]");
      if (count) count.textContent = "加载失败";
      window.lucide?.createIcons();
    }

    renderApplicationList(applications = this.filteredApplications) {
      const list = this.querySelector("[data-application-list]");
      if (!list) return;
      list.replaceChildren();
      if (!this.applications.length) {
        list.append(this.emptyState("panels-top-left", "暂无应用", "当前项目还没有工作台应用", this.canCreate ? {
          label: "新增应用",
          onClick: (event) => this.openCreateApplication(event.currentTarget),
        } : null));
        return;
      }
      if (!applications.length) {
        list.append(this.emptyState("search-x", "未找到匹配应用", "请调整筛选关键词或新增应用", this.canCreate ? {
          label: "新增应用",
          onClick: (event) => this.openCreateApplication(event.currentTarget),
        } : null));
        return;
      }
      applications.forEach((application) => {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "application-settings-list-item";
        button.classList.toggle("is-active", application.applicationId === this.selectedApplicationId);
        button.setAttribute("aria-pressed", String(application.applicationId === this.selectedApplicationId));

        const mark = document.createElement("span");
        mark.className = "application-settings-app-mark";
        mark.style.color = application.color;
        mark.style.backgroundColor = application.softColor;
        mark.append(iconElement(application.iconKey, 19));

        const copy = document.createElement("span");
        copy.className = "application-settings-list-copy";
        const name = document.createElement("strong");
        name.textContent = application.name;
        const meta = document.createElement("small");
        meta.textContent = `${application.menus?.length || 0} 个菜单 · ${application.applicationKey}`;
        copy.append(name, meta);

        const state = document.createElement("span");
        state.className = `application-settings-mini-status${application.enabled ? " is-enabled" : ""}`;
        state.textContent = application.enabled ? "启用" : "停用";
        button.append(mark, copy, state);
        button.addEventListener("click", () => {
          this.selectedApplicationId = application.applicationId;
          this.render();
        });
        list.append(button);
      });
    }

    renderApplicationDetail() {
      const detail = this.querySelector("[data-application-detail]");
      if (!detail) return;
      detail.replaceChildren();
      const application = this.selectedApplication;
      if (!application) {
        detail.append(this.emptyState("panel-top", "请选择应用", "从左侧选择需要维护的工作台应用"));
        return;
      }

      const header = document.createElement("header");
      header.className = "application-settings-detail-header";
      const identity = document.createElement("div");
      identity.className = "application-settings-detail-identity";
      const mark = document.createElement("span");
      mark.className = "application-settings-app-mark is-large";
      mark.style.color = application.color;
      mark.style.backgroundColor = application.softColor;
      mark.append(iconElement(application.iconKey, 21));
      const copy = document.createElement("span");
      const name = document.createElement("strong");
      name.textContent = application.name;
      const key = document.createElement("code");
      key.textContent = application.applicationKey;
      copy.append(name, key);
      identity.append(mark, copy, statusElement(application.enabled));

      const actions = document.createElement("div");
      actions.className = "application-settings-detail-actions";
      if (this.canUpdate) {
        const edit = document.createElement("button");
        edit.type = "button";
        edit.className = "resource-secondary-button";
        edit.append(iconElement("pencil", 15), document.createTextNode("编辑应用"));
        edit.addEventListener("click", (event) => this.openEditApplication(application, event.currentTarget));
        actions.append(edit);
      }
      if (this.canDelete) {
        const remove = document.createElement("button");
        remove.type = "button";
        remove.className = "resource-secondary-button application-settings-danger-button";
        remove.append(iconElement("trash-2", 15), document.createTextNode("删除应用"));
        remove.addEventListener("click", () => void this.removeApplication(application));
        actions.append(remove);
      }
      if (this.canCreate) {
        const create = document.createElement("button");
        create.type = "button";
        create.className = "resource-primary-button";
        create.append(iconElement("plus", 15), document.createTextNode("新增菜单"));
        create.addEventListener("click", (event) => this.openCreateMenu(event.currentTarget));
        actions.append(create);
      }
      header.append(identity, actions);
      detail.append(header);

      const menus = this.orderedMenus(application.menus || []);
      if (!menus.length) {
        detail.append(this.emptyState("list-tree", "暂无应用菜单", "该应用尚未配置工作台入口", this.canCreate ? {
          label: "新增菜单",
          onClick: (event) => this.openCreateMenu(event.currentTarget),
        } : null));
        return;
      }

      const wrap = document.createElement("div");
      wrap.className = "application-settings-table-wrap";
      const table = document.createElement("table");
      table.className = "resource-table application-settings-menu-table";
      const thead = document.createElement("thead");
      const heading = document.createElement("tr");
      ["菜单", "路径 / 组件", "权限模块", "排序", "状态", "操作"].forEach((label) => {
        const th = document.createElement("th");
        th.textContent = label;
        heading.append(th);
      });
      thead.append(heading);
      const tbody = document.createElement("tbody");
      menus.forEach(({ menu, depth }) => tbody.append(this.menuRow(application, menu, depth)));
      table.append(thead, tbody);
      wrap.append(table);
      detail.append(wrap);
    }

    orderedMenus(menus) {
      const compare = (left, right) => left.orderNum - right.orderNum || left.menuId - right.menuId;
      const roots = menus.filter((menu) => !menu.parentMenuId).sort(compare);
      const known = new Set(roots.map((menu) => menu.menuId));
      const rows = [];
      roots.forEach((menu) => {
        rows.push({ menu, depth: 0 });
        if (menu.nodeType === "DIRECTORY") {
          menus.filter((child) => child.parentMenuId === menu.menuId).sort(compare).forEach((child) => rows.push({ menu: child, depth: 1 }));
        }
      });
      menus.filter((menu) => menu.parentMenuId && !known.has(menu.parentMenuId)).sort(compare).forEach((menu) => rows.push({ menu, depth: 0 }));
      return rows;
    }

    menuRow(application, menu, depth) {
      const row = document.createElement("tr");
      const nameCell = document.createElement("td");
      const identity = document.createElement("span");
      identity.className = "application-settings-menu-name";
      identity.style.setProperty("--menu-depth", String(depth));
      identity.append(iconElement(menu.nodeType === "DIRECTORY" ? "folder" : menu.iconKey, 16));
      const copy = document.createElement("span");
      const name = document.createElement("strong");
      name.textContent = menu.title;
      const key = document.createElement("small");
      key.textContent = menu.menuKey;
      copy.append(name, key);
      identity.append(copy);
      nameCell.append(identity);

      const targetCell = document.createElement("td");
      const target = document.createElement("span");
      target.className = "application-settings-menu-target";
      const path = document.createElement("code");
      path.textContent = menu.nodeType === "DIRECTORY" ? "目录" : menu.path;
      const component = document.createElement("small");
      component.textContent = menu.nodeType === "DIRECTORY" ? "—" : menu.componentKey;
      target.append(path, component);
      targetCell.append(target);

      const permissionCell = textCell(menu.permissionModule || "—");
      const orderCell = textCell(menu.orderNum);
      const stateCell = document.createElement("td");
      stateCell.append(statusElement(menu.enabled));
      const actionCell = document.createElement("td");
      actionCell.className = "resource-actions-cell";
      const actions = document.createElement("div");
      actions.className = "resource-row-actions";
      if (this.canUpdate) {
        const edit = actionButton("pencil", "编辑菜单");
        edit.addEventListener("click", (event) => this.openEditMenu(menu, event.currentTarget));
        actions.append(edit);
      }
      if (this.canDelete) {
        const remove = actionButton("trash-2", "删除菜单", "danger");
        remove.addEventListener("click", () => void this.removeMenu(application, menu));
        actions.append(remove);
      }
      actionCell.append(actions);
      row.append(nameCell, targetCell, permissionCell, orderCell, stateCell, actionCell);
      return row;
    }

    emptyState(icon, title, description, action = null) {
      const empty = document.createElement("div");
      empty.className = "resource-empty application-settings-empty";
      empty.append(iconElement(icon, 30));
      const strong = document.createElement("strong");
      strong.textContent = title;
      const copy = document.createElement("span");
      copy.textContent = description;
      empty.append(strong, copy);
      if (action) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "resource-secondary-button";
        button.append(iconElement("plus", 15), document.createTextNode(action.label));
        button.addEventListener("click", action.onClick);
        empty.append(button);
      }
      return empty;
    }

    // loadApplicationCatalog 跨院区搜索可复用的应用配置，仅用于当前项目的复制新增流程。
    async loadApplicationCatalog() {
      if (!this.canCreate) return;
      const search = this.querySelector("[data-application-library-search]");
      const query = String(search?.value || "").trim();
      const sequence = ++this.catalogRequestSequence;
      this.setCatalogState("正在搜索其他院区应用…", true);
      try {
        const rows = await this.request(`/application-catalog?query=${encodeURIComponent(query)}`);
        if (sequence !== this.catalogRequestSequence) return;
        this.applicationCatalog = Array.isArray(rows) ? rows : [];
        this.renderApplicationCatalog();
      } catch (error) {
        if (sequence !== this.catalogRequestSequence) return;
        this.applicationCatalog = [];
        this.renderApplicationCatalog(error instanceof Error ? error.message : "跨院区应用读取失败");
      }
    }

    // renderApplicationCatalog 渲染来源院区、配置规模和目标项目重复状态，不使用悬浮下拉以避免弹窗裁切。
    renderApplicationCatalog(errorMessage = "") {
      const results = this.querySelector("[data-application-library-results]");
      const count = this.querySelector("[data-application-library-count]");
      if (!results) return;
      results.replaceChildren();
      if (count) count.textContent = errorMessage ? "读取失败" : `${this.applicationCatalog.length} 个可选模板`;
      if (errorMessage) {
        this.setCatalogState(errorMessage, false, "error");
        return;
      }
      if (!this.applicationCatalog.length) {
        this.setCatalogState("其他院区暂无匹配应用", false);
        return;
      }
      this.setCatalogState("", false);
      this.applicationCatalog.forEach((catalogItem) => {
        const application = catalogItem.application || {};
        const selected = this.selectedCatalogItem?.sourceApplicationId === application.applicationId;
        const button = document.createElement("button");
        button.type = "button";
        button.className = "application-settings-library-item";
        button.classList.toggle("is-selected", selected);
        button.classList.toggle("is-added", Boolean(catalogItem.alreadyAdded));
        button.disabled = Boolean(catalogItem.alreadyAdded);
        button.setAttribute("role", "option");
        button.setAttribute("aria-selected", String(selected));

        const mark = document.createElement("span");
        mark.className = "application-settings-app-mark";
        mark.style.color = application.color || "#38D9E8";
        mark.style.backgroundColor = application.softColor || "#102B35";
        mark.append(iconElement(application.iconKey, 17));

        const identity = document.createElement("span");
        identity.className = "application-settings-library-identity";
        const name = document.createElement("strong");
        name.textContent = application.name || "未命名应用";
        const key = document.createElement("code");
        key.textContent = application.applicationKey || "—";
        identity.append(name, key);

        const source = document.createElement("span");
        source.className = "application-settings-library-source";
        const sourceName = catalogItem.sourceCampusName || catalogItem.sourceProjectName || "未绑定院区";
        source.append(iconElement("building-2", 14), document.createTextNode(sourceName));
        if (catalogItem.sourceProjectName && catalogItem.sourceProjectName !== sourceName) {
          const project = document.createElement("small");
          project.textContent = catalogItem.sourceProjectName;
          source.append(project);
        }

        const meta = document.createElement("span");
        meta.className = "application-settings-library-meta";
        meta.textContent = `${catalogItem.menuCount || 0} 菜单 · ${catalogItem.buttonPermissionCount || 0} 按钮`;

        const state = document.createElement("span");
        state.className = `application-settings-library-badge${catalogItem.alreadyAdded ? " is-added" : ""}`;
        state.textContent = catalogItem.alreadyAdded ? "已添加" : (selected ? "已选择" : "选择");
        button.append(mark, identity, source, meta, state);
        button.addEventListener("click", () => this.selectCatalogApplication(catalogItem));
        results.append(button);
      });
      window.lucide?.createIcons();
    }

    // setCatalogState 更新跨院区目录的加载、空数据和失败状态。
    setCatalogState(message, loading, tone = "default") {
      const state = this.querySelector("[data-application-library-state]");
      const results = this.querySelector("[data-application-library-results]");
      if (state) {
        state.hidden = !message;
        state.className = `application-settings-library-state${tone === "error" ? " is-error" : ""}`;
        state.textContent = message;
      }
      results?.setAttribute("aria-busy", String(loading));
    }

    // selectCatalogApplication 将源应用元数据填入目标表单；应用标识保持不变，其余字段允许目标院区调整。
    selectCatalogApplication(catalogItem) {
      if (catalogItem.alreadyAdded || !this.applicationForm) return;
      const application = catalogItem.application || {};
      const form = this.applicationForm;
      this.selectedCatalogItem = {
        ...catalogItem,
        sourceApplicationId: application.applicationId,
      };
      form.dataset.mode = "copy";
      form.dataset.sourceProjectId = String(catalogItem.sourceProjectId || 0);
      form.dataset.sourceApplicationId = String(application.applicationId || 0);
      this.ensureSelectOption(form.elements.iconKey, application.iconKey);
      form.elements.name.value = application.name || "";
      form.elements.applicationKey.value = application.applicationKey || "";
      form.elements.applicationKey.disabled = true;
      form.elements.shortName.value = application.shortName || "";
      form.elements.iconKey.value = application.iconKey || "layout-grid";
      form.elements.orderNum.value = String(this.nextOrder(this.applications));
      form.elements.description.value = application.description || "";
      form.elements.enabled.checked = Boolean(application.enabled);
      form.elements.copyMenus.disabled = false;
      form.elements.copyMenus.checked = true;
      this.setApplicationColor("color", "colorText", application.color || "#2563EB");
      this.setApplicationColor("softColor", "softColorText", application.softColor || "#DBEAFE");
      this.populateDefaultPaths(application.defaultPath || "", application);
      this.syncCopyMenuOption();
      this.setApplicationSubmitLabel("复制到当前院区");
      this.renderApplicationCatalog();
    }

    // clearCatalogSelection 切回空白新增，并清除所有源院区引用，避免误走复制接口。
    clearCatalogSelection(resetFields = false) {
      if (!this.applicationForm) return;
      const form = this.applicationForm;
      this.selectedCatalogItem = null;
      form.dataset.mode = "create";
      form.dataset.sourceProjectId = "0";
      form.dataset.sourceApplicationId = "0";
      form.elements.applicationKey.disabled = false;
      form.elements.copyMenus.checked = true;
      form.elements.copyMenus.disabled = true;
      if (resetFields) {
        form.elements.name.value = "";
        form.elements.applicationKey.value = "";
        form.elements.shortName.value = "";
        form.elements.iconKey.value = "layout-grid";
        form.elements.orderNum.value = String(this.nextOrder(this.applications));
        form.elements.description.value = "";
        form.elements.enabled.checked = true;
        this.setApplicationColor("color", "colorText", "#2563EB");
        this.setApplicationColor("softColor", "softColorText", "#DBEAFE");
        this.populateDefaultPaths("", null);
      }
      this.syncCopyMenuOption();
      this.setApplicationSubmitLabel("保存应用");
      this.renderApplicationCatalog();
      form.elements.name.focus();
    }

    // syncCopyMenuOption keeps the default route meaningful when no source menus will be copied.
    syncCopyMenuOption() {
      const form = this.applicationForm;
      if (!form) return;
      const copying = form.dataset.mode === "copy";
      const copyMenus = copying && form.elements.copyMenus.checked;
      form.elements.defaultPath.disabled = copying && !copyMenus;
      if (copying && !copyMenus) form.elements.defaultPath.value = "";
    }

    // setApplicationSubmitLabel reflects whether the dialog will create, copy, or update an application.
    setApplicationSubmitLabel(label) {
      const submit = this.applicationForm?.querySelector("[data-form-submit]");
      if (submit) submit.textContent = label;
    }

    openCreateApplication(invoker) {
      if (!this.canCreate || !this.applicationForm || !this.applicationDialog) return;
      const form = this.applicationForm;
      form.reset();
      form.dataset.mode = "create";
      form.dataset.applicationId = "0";
      form.dataset.version = "0";
      form.dataset.sourceProjectId = "0";
      form.dataset.sourceApplicationId = "0";
      form.elements.applicationKey.disabled = false;
      form.elements.iconKey.value = "layout-grid";
      form.elements.orderNum.value = String(this.nextOrder(this.applications));
      form.elements.enabled.checked = true;
      this.setApplicationColor("color", "colorText", "#2563EB");
      this.setApplicationColor("softColor", "softColorText", "#DBEAFE");
      this.populateDefaultPaths("", null);
      form.elements.copyMenus.checked = true;
      form.elements.copyMenus.disabled = true;
      this.syncCopyMenuOption();
      const library = this.querySelector("[data-application-library]");
      if (library) library.hidden = false;
      const librarySearch = this.querySelector("[data-application-library-search]");
      if (librarySearch) librarySearch.value = "";
      this.applicationCatalog = [];
      this.selectedCatalogItem = null;
      this.renderApplicationCatalog();
      this.setApplicationSubmitLabel("保存应用");
      this.querySelector("[data-application-dialog-title]").textContent = "新增业务应用";
      this.openDialog(this.applicationDialog, invoker);
      void this.loadApplicationCatalog();
    }

    openEditApplication(application, invoker) {
      if (!this.canUpdate || !this.applicationForm || !this.applicationDialog) return;
      const form = this.applicationForm;
      form.reset();
      form.dataset.mode = "edit";
      form.dataset.applicationId = String(application.applicationId);
      form.dataset.version = String(application.version);
      form.dataset.sourceProjectId = "0";
      form.dataset.sourceApplicationId = "0";
      this.ensureSelectOption(form.elements.iconKey, application.iconKey);
      form.elements.name.value = application.name || "";
      form.elements.applicationKey.value = application.applicationKey || "";
      form.elements.applicationKey.disabled = true;
      form.elements.shortName.value = application.shortName || "";
      form.elements.iconKey.value = application.iconKey || "layout-grid";
      form.elements.orderNum.value = String(application.orderNum || 0);
      form.elements.description.value = application.description || "";
      form.elements.enabled.checked = Boolean(application.enabled);
      this.setApplicationColor("color", "colorText", application.color || "#2563EB");
      this.setApplicationColor("softColor", "softColorText", application.softColor || "#DBEAFE");
      this.populateDefaultPaths(application.defaultPath || "", application);
      this.syncCopyMenuOption();
      const library = this.querySelector("[data-application-library]");
      if (library) library.hidden = true;
      this.selectedCatalogItem = null;
      this.setApplicationSubmitLabel("保存应用");
      this.querySelector("[data-application-dialog-title]").textContent = "编辑应用";
      this.openDialog(this.applicationDialog, invoker);
    }

    setApplicationColor(colorName, textName, value) {
      const color = String(value || "").toUpperCase();
      this.applicationForm.elements[colorName].value = color;
      this.applicationForm.elements[textName].value = color;
    }

    populateDefaultPaths(current, application = this.selectedApplication) {
      const select = this.applicationForm.elements.defaultPath;
      select.replaceChildren(new Option("未设置", ""));
      const paths = (application?.menus || []).filter((menu) => menu.nodeType === "PAGE" && menu.path);
      paths.forEach((menu) => select.add(new Option(`${menu.title} · ${menu.path}`, menu.path)));
      if (current && !paths.some((menu) => menu.path === current)) select.add(new Option(current, current));
      select.value = current;
    }

    async saveApplication() {
      const form = this.applicationForm;
      if (!form?.reportValidity()) return;
      const key = form.elements.applicationKey.value.trim();
      const color = form.elements.colorText.value.trim().toUpperCase();
      const softColor = form.elements.softColorText.value.trim().toUpperCase();
      if (!keyPattern.test(key)) return this.setFormError(form, "应用标识必须使用小写字母、数字和连字符");
      if (!colorPattern.test(color) || !colorPattern.test(softColor)) return this.setFormError(form, "应用颜色必须是六位十六进制颜色");
      const payload = {
        applicationKey: key,
        name: form.elements.name.value.trim(),
        shortName: form.elements.shortName.value.trim(),
        description: form.elements.description.value.trim(),
        iconKey: form.elements.iconKey.value,
        color,
        softColor,
        orderNum: Number(form.elements.orderNum.value || 0),
        enabled: form.elements.enabled.checked,
        defaultPath: form.elements.defaultPath.value,
        version: Number(form.dataset.version || 0),
      };
      const editing = form.dataset.mode === "edit";
      const copying = form.dataset.mode === "copy";
      const applicationId = Number(form.dataset.applicationId || 0);
      if (!editing && this.applications.some((application) => application.applicationKey.toLocaleLowerCase("zh-CN") === key.toLocaleLowerCase("zh-CN"))) {
        return this.setFormError(form, "当前院区已存在该应用标识");
      }
      this.setFormPending(form, true);
      this.setFormError(form, "");
      try {
        const copyPayload = {
          sourceProjectId: Number(form.dataset.sourceProjectId || 0),
          sourceApplicationId: Number(form.dataset.sourceApplicationId || 0),
          copyMenus: form.elements.copyMenus.checked,
          application: {
            applicationKey: payload.applicationKey,
            name: payload.name,
            shortName: payload.shortName,
            description: payload.description,
            iconKey: payload.iconKey,
            color: payload.color,
            softColor: payload.softColor,
            orderNum: payload.orderNum,
            enabled: payload.enabled,
            defaultPath: payload.defaultPath,
          },
        };
        const path = editing ? `/applications/${applicationId}` : (copying ? "/application-copies" : "/applications");
        const saved = await this.request(path, {
          method: editing ? "PUT" : "POST",
          body: JSON.stringify(copying ? copyPayload : payload),
        });
        this.applicationDialog.close();
        this.toast(editing ? "应用设置已保存" : (copying ? "应用、菜单与按钮权限已复制" : "应用已创建"));
        await this.load(saved?.applicationId || applicationId);
      } catch (error) {
        this.setFormError(form, error instanceof Error ? error.message : "应用保存失败");
      } finally {
        this.setFormPending(form, false);
      }
    }

    async removeApplication(application) {
      if (!this.canDelete || !window.confirm(`确定删除“${application.name}”及其全部菜单配置吗？`)) return;
      this.setWorkspaceBusy(true);
      try {
        await this.request(`/applications/${application.applicationId}`, { method: "DELETE" });
        this.toast("应用已删除");
        await this.load(0);
      } catch (error) {
        this.toast(error instanceof Error ? error.message : "应用删除失败", "error");
      } finally {
        this.setWorkspaceBusy(false);
      }
    }

    openCreateMenu(invoker) {
      const application = this.selectedApplication;
      if (!application || !this.canCreate || !this.menuForm || !this.menuDialog) return;
      const form = this.menuForm;
      form.reset();
      form.dataset.mode = "create";
      form.dataset.menuId = "0";
      form.dataset.version = "0";
      form.elements.nodeType.disabled = false;
      form.elements.menuKey.disabled = false;
      form.elements.nodeType.value = "PAGE";
      form.elements.iconKey.value = "layout-grid";
      form.elements.orderNum.value = String(this.nextOrder(application.menus || []));
      form.elements.enabled.checked = true;
      form.elements.navigationVisible.checked = true;
      form.querySelector('input[name="permissionBit"][value="1"]').checked = true;
      this.populateParentMenus(null);
      this.renderButtonPermissions([]);
      this.syncMenuNodeType();
      this.querySelector("[data-menu-dialog-title]").textContent = "新增菜单";
      this.openDialog(this.menuDialog, invoker);
    }

    openEditMenu(menu, invoker) {
      if (!this.canUpdate || !this.menuForm || !this.menuDialog) return;
      const form = this.menuForm;
      form.reset();
      form.dataset.mode = "edit";
      form.dataset.menuId = String(menu.menuId);
      form.dataset.version = String(menu.version);
      this.ensureSelectOption(form.elements.iconKey, menu.iconKey);
      form.elements.nodeType.value = menu.nodeType;
      form.elements.nodeType.disabled = true;
      form.elements.title.value = menu.title || "";
      form.elements.menuKey.value = menu.menuKey || "";
      form.elements.menuKey.disabled = true;
      form.elements.iconKey.value = menu.iconKey || "layout-grid";
      form.elements.orderNum.value = String(menu.orderNum || 0);
      form.elements.path.value = menu.path || "";
      form.elements.componentKey.value = menu.componentKey || "";
      form.elements.groupName.value = menu.groupName || "";
      form.elements.permissionModule.value = menu.permissionModule || "";
      form.elements.enabled.checked = Boolean(menu.enabled);
      form.elements.navigationVisible.checked = Boolean(menu.navigationVisible);
      form.elements.patientContextRequired.checked = Boolean(menu.patientContextRequired);
      form.querySelectorAll('input[name="permissionBit"]').forEach((input) => {
        input.checked = (Number(menu.permissionMask || 0) & Number(input.value)) !== 0;
      });
      this.populateParentMenus(menu.parentMenuId);
      this.renderButtonPermissions(menu.buttonPermissions || []);
      this.syncMenuNodeType();
      this.querySelector("[data-menu-dialog-title]").textContent = "编辑菜单";
      this.openDialog(this.menuDialog, invoker);
    }

    populateParentMenus(current) {
      const select = this.menuForm.elements.parentMenuId;
      select.replaceChildren(new Option("根级菜单", ""));
      (this.selectedApplication?.menus || []).filter((menu) => menu.nodeType === "DIRECTORY").sort((a, b) => a.orderNum - b.orderNum).forEach((menu) => {
        select.add(new Option(menu.title, String(menu.menuId)));
      });
      select.value = current ? String(current) : "";
    }

    syncMenuNodeType() {
      const directory = this.menuForm.elements.nodeType.value === "DIRECTORY";
      this.menuForm.querySelectorAll("[data-page-field]").forEach((field) => {
        field.hidden = directory;
        field.querySelectorAll("input, select, textarea, button").forEach((control) => {
          control.disabled = directory || control.dataset.immutable === "true";
        });
      });
      this.menuForm.elements.path.required = !directory;
      this.menuForm.elements.componentKey.required = !directory;
    }

    renderButtonPermissions(buttons) {
      const list = this.querySelector("[data-button-permission-list]");
      if (!list) return;
      list.replaceChildren();
      buttons.forEach((button) => this.addButtonPermission(button));
    }

    addButtonPermission(button = null) {
      const list = this.querySelector("[data-button-permission-list]");
      if (!list) return;
      const row = document.createElement("div");
      row.className = "application-settings-button-permission-row";
      row.dataset.buttonId = String(button?.buttonId || 0);
      const code = document.createElement("input");
      code.type = "text";
      code.placeholder = "BUTTON_CODE";
      code.maxLength = 64;
      code.value = button?.code || "";
      code.disabled = Boolean(button?.buttonId);
      code.dataset.immutable = String(Boolean(button?.buttonId));
      code.addEventListener("input", () => { code.value = code.value.toUpperCase(); });
      const name = document.createElement("input");
      name.type = "text";
      name.placeholder = "权限名称";
      name.maxLength = 80;
      name.value = button?.name || "";
      name.disabled = Boolean(button?.buttonId);
      name.dataset.immutable = String(Boolean(button?.buttonId));
      const remove = actionButton(button?.buttonId ? "lock-keyhole" : "x", button?.buttonId ? "已保存的按钮权限不可修改" : "移除按钮权限");
      remove.disabled = Boolean(button?.buttonId);
      remove.dataset.immutable = String(Boolean(button?.buttonId));
      if (!button?.buttonId) remove.addEventListener("click", () => row.remove());
      row.append(code, name, remove);
      list.append(row);
      window.lucide?.createIcons();
      if (!button) code.focus();
    }

    buttonPermissions() {
      return [...this.querySelectorAll("[data-button-permission-list] .application-settings-button-permission-row")].map((row) => ({
        buttonId: Number(row.dataset.buttonId || 0),
        code: row.querySelector("input:first-child").value.trim().toUpperCase(),
        name: row.querySelector("input:nth-child(2)").value.trim(),
      }));
    }

    async saveMenu() {
      const application = this.selectedApplication;
      const form = this.menuForm;
      if (!application || !form?.reportValidity()) return;
      const directory = form.elements.nodeType.value === "DIRECTORY";
      const key = form.elements.menuKey.value.trim();
      if (!keyPattern.test(key)) return this.setFormError(form, "菜单标识必须使用小写字母、数字和连字符");
      if (!directory && (!form.elements.path.value.startsWith("/") || form.elements.path.value.includes(".."))) return this.setFormError(form, "菜单路径必须是站内绝对路径");
      if (!directory && !keyPattern.test(form.elements.componentKey.value.trim())) return this.setFormError(form, "页面组件标识必须使用小写字母、数字和连字符");
      const permissionModule = form.elements.permissionModule.value.trim().toUpperCase();
      if (!directory && permissionModule && !codePattern.test(permissionModule)) return this.setFormError(form, "权限模块必须使用大写字母、数字和下划线");
      const buttons = directory ? [] : this.buttonPermissions();
      for (const button of buttons) {
        if (!codePattern.test(button.code) || !button.name) return this.setFormError(form, "请完整填写按钮权限编码和名称");
      }
      const parentMenuId = directory || !form.elements.parentMenuId.value ? null : Number(form.elements.parentMenuId.value);
      const parent = (application.menus || []).find((menu) => menu.menuId === parentMenuId);
      const permissionMask = directory ? 0 : [...form.querySelectorAll('input[name="permissionBit"]:checked')].reduce((mask, input) => mask | Number(input.value), 0);
      const payload = {
        nodeType: directory ? "DIRECTORY" : "PAGE",
        menuKey: key,
        title: form.elements.title.value.trim(),
        iconKey: form.elements.iconKey.value,
        parentMenuId,
        orderNum: Number(form.elements.orderNum.value || 0),
        path: directory ? "" : form.elements.path.value.trim(),
        componentKey: directory ? "" : form.elements.componentKey.value.trim(),
        groupName: directory ? "" : (parent?.title || form.elements.groupName.value.trim()),
        permissionModule: directory ? "" : permissionModule,
        permissionMask,
        buttonPermissions: buttons,
        enabled: form.elements.enabled.checked,
        navigationVisible: directory ? true : form.elements.navigationVisible.checked,
        patientContextRequired: directory ? false : form.elements.patientContextRequired.checked,
        version: Number(form.dataset.version || 0),
      };
      const editing = form.dataset.mode === "edit";
      const menuId = Number(form.dataset.menuId || 0);
      this.setFormPending(form, true);
      this.setFormError(form, "");
      try {
        await this.request(editing ? `/applications/${application.applicationId}/menus/${menuId}` : `/applications/${application.applicationId}/menus`, {
          method: editing ? "PUT" : "POST",
          body: JSON.stringify(payload),
        });
        this.menuDialog.close();
        this.toast(editing ? "菜单设置已保存" : "菜单已创建");
        await this.load(application.applicationId);
      } catch (error) {
        this.setFormError(form, error instanceof Error ? error.message : "菜单保存失败");
      } finally {
        this.setFormPending(form, false);
      }
    }

    async removeMenu(application, menu) {
      if (!this.canDelete || !window.confirm(`确定删除菜单“${menu.title}”吗？`)) return;
      this.setWorkspaceBusy(true);
      try {
        await this.request(`/applications/${application.applicationId}/menus/${menu.menuId}`, { method: "DELETE" });
        this.toast("菜单已删除");
        await this.load(application.applicationId);
      } catch (error) {
        this.toast(error instanceof Error ? error.message : "菜单删除失败", "error");
      } finally {
        this.setWorkspaceBusy(false);
      }
    }

    openDialog(dialog, invoker) {
      dialog._invoker = invoker || document.activeElement;
      this.setFormError(dialog.querySelector("form"), "");
      dialog.showModal();
      window.lucide?.createIcons();
      window.requestAnimationFrame(() => dialog.querySelector("input:not([disabled]), select:not([disabled])")?.focus());
    }

    setFormPending(form, pending) {
      form.setAttribute("aria-busy", String(pending));
      form.querySelectorAll("[data-form-submit], [data-dialog-close]").forEach((button) => { button.disabled = pending; });
    }

    setFormError(form, message) {
      const error = form?.querySelector("[data-form-error]");
      if (!error) return;
      const text = String(message || "").trim();
      error.hidden = !text;
      error.textContent = text;
    }

    ensureSelectOption(select, value) {
      if (!value || [...select.options].some((option) => option.value === value)) return;
      select.add(new Option(`${value}（当前）`, value));
    }

    nextOrder(rows) {
      return rows.reduce((maximum, row) => Math.max(maximum, Number(row.orderNum || 0)), 0) + 10;
    }
  }

  if (!window.customElements.get("emis-application-settings")) {
    window.customElements.define("emis-application-settings", EmisApplicationSettings);
  }
})();
