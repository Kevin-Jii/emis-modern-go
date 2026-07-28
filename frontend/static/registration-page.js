/**
 * 文件名称：registration-page.js
 * 功能说明：实现登记页面相关的浏览器交互、状态管理与请求处理。
 * Git 用户：Sigma <jeckwell@126.com>
 * 记录时间：2026-07-29 03:22:48 +0800
 */
(() => {
  "use strict";

  const resourceConfig = {
    "dog-vaccinations": {
      icon: "syringe",
      title: "犬伤注射登记",
      filters: ["dates", "condition", "vaccineType"],
      columns: [
        ["vaccinationDate", "日期"], ["vaccineType", "注射类型"], ["patientName", "患者姓名"],
        ["sexCode", "性别"], ["professionCode", "职业"], ["phone", "联系电话"],
        ["vaccineBatchNumber", "疫苗批号"], ["nurseName", "注射护士"],
      ],
      actions: [],
    },
    "dog-injuries": {
      icon: "stethoscope",
      title: "犬伤门诊登记",
      filters: ["dates", "condition", "treatmentCount"],
      columns: [
        ["workDate", "日期"], ["patientName", "患者姓名"], ["sexCode", "性别"],
        ["identityNumber", "身份证号"], ["hurtDate", "被伤日期"], ["hurtSite", "被伤地点"],
        ["hurtAnimalCode", "伤人动物"], ["exposureGrade", "暴露等级"], ["hurtLocation", "伤口部位"],
        ["woundTreatmentCode", "伤口处置"], ["treatmentCount", "治疗次数"],
      ],
      actions: ["vaccination", "edit", "delete"],
    },
    "general-patients": {
      icon: "user-round",
      title: "普通患者登记",
      filters: ["dates", "condition", "destination"],
      columns: [
        ["registeredAt", "登记时间"], ["patientName", "患者姓名"], ["visitCard", "就诊卡号"],
        ["sexCode", "性别"], ["birthDate", "出生日期"], ["age", "年龄"], ["temperature", "体温"],
        ["pulse", "脉搏"], ["bloodPressure", "血压"], ["oxygenSaturation", "血氧"],
        ["symptoms", "症状"], ["destinationCode", "患者去向"], ["remark", "备注"],
      ],
      actions: ["edit", "delete"],
    },
    "fever-patients": {
      icon: "thermometer",
      title: "发热患者登记",
      filters: ["dates", "condition", "visitType", "triageDestination"],
      columns: [
        ["patientName", "患者姓名"], ["sexCode", "性别"], ["age", "年龄"], ["temperature", "体温"],
        ["respiratorySymptoms", "呼吸道症状"], ["gastrointestinalSymptoms", "肠胃道症状"],
        ["otherSymptoms", "其他症状"], ["bodyPain", "全身疼痛"], ["similarSymptomExposure", "类似症状接触"],
        ["similarCaseContact", "类似病例接触史"], ["recentTravelAbroad", "出国（境）史"],
        ["poultryContact", "禽接触史"], ["suspectedInfectious", "疑似传染病"],
        ["fromRiskArea", "风险地区"], ["visitType", "就诊类型"], ["triageDestination", "分诊去向"],
        ["registeredAt", "预检日期"], ["registeredByName", "预检人员"], ["remark", "备注"],
      ],
      actions: ["edit", "delete", "epidemiology"],
    },
    "infectious-diseases": {
      icon: "shield-alert",
      title: "传染病登记",
      filters: ["dates", "condition", "triageDestination"],
      columns: [
        ["patientName", "患者姓名"], ["sexCode", "性别"], ["age", "年龄"], ["temperature", "体温"],
        ["respiratorySymptoms", "呼吸道症状"], ["gastrointestinalSymptoms", "肠胃道症状"],
        ["otherSymptoms", "其他症状"], ["bodyPain", "全身疼痛"], ["similarSymptomExposure", "类似症状接触"],
        ["similarCaseContact", "类似病例接触史"], ["recentTravelAbroad", "出国（境）史"],
        ["poultryContact", "禽接触史"], ["suspectedInfectious", "疑似传染病"],
        ["triageDestination", "分诊去向"], ["registeredAt", "预检日期"], ["registeredByName", "预检人员"],
        ["occupation", "职业"], ["workplace", "工作单位"], ["remark", "备注"],
      ],
      actions: ["edit", "delete"],
    },
  };

  const commonFields = [
    { section: "患者信息", key: "patientName", label: "患者姓名", required: true },
    { section: "患者信息", key: "identityNumber", label: "身份证号" },
    { section: "患者信息", key: "visitCard", label: "就诊卡号" },
    { section: "患者信息", key: "medicalRecordNo", label: "病案号" },
    { section: "患者信息", key: "sexCode", label: "性别", type: "select", options: [["", "请选择"], ["0", "男"], ["1", "女"]] },
    { section: "患者信息", key: "birthDate", label: "出生日期", type: "date" },
    { section: "患者信息", key: "age", label: "年龄", type: "number" },
    { section: "患者信息", key: "ageUnit", label: "年龄单位", type: "select", options: [["", "请选择"], ["0", "岁"], ["1", "月"], ["2", "天"]] },
    { section: "患者信息", key: "phone", label: "联系电话", type: "tel" },
    { section: "患者信息", key: "currentAddress", label: "现居住地址", type: "textarea", full: true },
    { section: "患者信息", key: "householdAddress", label: "户籍地址", type: "textarea", full: true },
    { section: "登记信息", key: "registeredAt", label: "登记时间", type: "datetime-local" },
    { section: "登记信息", key: "status", label: "登记状态", type: "select", options: [["ACTIVE", "有效"], ["INACTIVE", "停用"], ["CANCELLED", "已取消"]] },
    { section: "登记信息", key: "remark", label: "备注", type: "textarea", full: true },
  ];

  const symptomFields = [
    { section: "症状与分诊", key: "temperature", label: "体温", suffix: "℃" },
    { section: "症状与分诊", key: "respiratorySymptoms", label: "呼吸道症状编码", type: "textarea", required: true, full: true, placeholder: "多个编码用逗号分隔" },
    { section: "症状与分诊", key: "gastrointestinalSymptoms", label: "肠胃道症状编码", type: "textarea", required: true, full: true, placeholder: "多个编码用逗号分隔" },
    { section: "症状与分诊", key: "otherSymptoms", label: "其他症状编码", type: "textarea", required: true, full: true, placeholder: "多个编码用逗号分隔" },
    { section: "症状与分诊", key: "otherSymptomDescription", label: "其他症状说明", type: "textarea", full: true },
    { section: "症状与分诊", key: "bodyPain", label: "全身疼痛", type: "checkbox" },
    { section: "症状与分诊", key: "similarSymptomExposure", label: "类似症状接触", type: "checkbox" },
    { section: "症状与分诊", key: "similarCaseContact", label: "类似病例接触史", type: "checkbox" },
    { section: "症状与分诊", key: "recentTravelAbroad", label: "近期出国（境）史", type: "checkbox" },
    { section: "症状与分诊", key: "poultryContact", label: "禽接触史", type: "checkbox" },
    { section: "症状与分诊", key: "suspectedInfectious", label: "疑似传染病", type: "checkbox" },
    { section: "症状与分诊", key: "triageDestination", label: "分诊去向", required: true },
    { section: "症状与分诊", key: "otherTriageDestination", label: "其他诊室" },
    { section: "症状与分诊", key: "precheckEmployeeNo", label: "预检人员工号", required: true },
    { section: "症状与分诊", key: "precheckEmployeeName", label: "预检人员姓名" },
  ];

  const epidemiologyFields = [
    { section: "患者信息", key: "patientName", label: "患者姓名" },
    { section: "患者信息", key: "temperature", label: "体温", suffix: "℃" },
    { section: "患者信息", key: "phone", label: "电话", type: "tel" },
    { section: "患者信息", key: "currentAddress", label: "现居住地址", type: "textarea", full: true },
    { section: "患者信息", key: "householdAddress", label: "户籍地址", type: "textarea", full: true },
    { section: "流行病学调查", key: "domesticRiskTravel", label: "21天内中高风险地区旅居史", type: "checkbox" },
    { section: "流行病学调查", key: "overseasTravel", label: "28天内境外旅居史", type: "checkbox" },
    { section: "流行病学调查", key: "riskAreaContact", label: "接触风险地区发热或呼吸道症状患者", type: "checkbox" },
    { section: "流行病学调查", key: "infectedPersonContact", label: "接触感染者或密切接触者", type: "checkbox" },
    { section: "流行病学调查", key: "clusterCase", label: "聚集性发病", type: "checkbox" },
    { section: "流行病学调查", key: "cohabitantCase", label: "共同居住者属于相关人员", type: "checkbox" },
    { section: "流行病学调查", key: "coldChainFoodWorker", label: "冷链食品监管或从业人员", type: "checkbox" },
    { section: "流行病学调查", key: "observationSiteWorker", label: "集中医学观察场所从业人员", type: "checkbox" },
    { section: "流行病学调查", key: "covidCareWorker", label: "发热门诊或急诊等相关人员", type: "checkbox" },
    { section: "流行病学调查", key: "borderContactWorker", label: "边境口岸或国际交通相关人员", type: "checkbox" },
    { section: "流行病学调查", key: "communityHealthMonitoring", label: "处于社区健康监测期", type: "checkbox" },
    { section: "流行病学调查", key: "recentCovidSymptoms", label: "近期相关症状编码", type: "textarea", full: true, placeholder: "多个编码用逗号分隔" },
    { section: "签名确认", key: "patientSignature", label: "患者签名" },
    { section: "签名确认", key: "patientSignedAt", label: "患者签名时间", type: "datetime-local" },
    { section: "签名确认", key: "clinicianSignature", label: "医护核实签名" },
    { section: "签名确认", key: "clinicianSignedAt", label: "医护签名时间", type: "datetime-local" },
  ];

  const vaccinationFields = [
    { section: "注射信息", key: "dogInjuryId", label: "犬伤登记 ID", type: "number", required: true },
    { section: "注射信息", key: "vaccinationDate", label: "注射日期", type: "date", required: true },
    { section: "注射信息", key: "vaccineType", label: "注射类型", type: "select", required: true, options: [["1", "疫苗"], ["2", "免疫球蛋白"], ["3", "抗血清"]] },
    { section: "注射信息", key: "vaccineBatchNumber", label: "疫苗批号", required: true },
    { section: "注射信息", key: "nurseName", label: "注射护士", required: true },
  ];

  // field 执行字段，并保持调用方约定的输入、输出和错误边界。
  const field = (key, label, extra = {}) => ({ section: "业务信息", key, label, ...extra });

  // formFields 执行表单，并保持调用方约定的输入、输出和错误边界。
  function formFields(resource, kind) {
    if (kind === "vaccination") return vaccinationFields;
    if (kind === "epidemiology") return epidemiologyFields;
    if (resource === "dog-injuries") {
      return commonFields.concat([
        field("workDate", "登记日期", { type: "date", required: true }),
        field("hurtDate", "被伤日期", { type: "date", required: true }),
        field("hurtSite", "被伤地点", { type: "textarea", full: true }),
        field("hurtAnimalCode", "伤人动物编码", { required: true }),
        field("hurtAnimalOther", "其他动物"),
        field("hurtLocation", "伤口部位"),
        field("professionCode", "职业编码"),
        field("hurtCountCode", "伤口数目编码", { required: true }),
        field("exposureGrade", "暴露等级", { type: "select", options: [["", "请选择"], ["1", "一级"], ["2", "二级"], ["3", "三级"]] }),
        field("woundTreatmentCode", "伤口处置编码", { required: true }),
        field("vaccineRequired", "需要接种疫苗", { type: "checkbox" }),
        field("immunoglobulinNeeded", "需要免疫球蛋白", { type: "checkbox" }),
        field("antiserumNeeded", "需要抗血清", { type: "checkbox" }),
        field("treatmentCount", "治疗次数编码"),
        field("workerName", "登记人员", { required: true }),
      ]);
    }
    if (resource === "general-patients") {
      return commonFields.concat([
        field("emergencySequence", "急诊序号", { type: "number" }),
        field("patientSourceId", "患者来源编码"),
        field("temperature", "体温", { suffix: "℃" }),
        field("pulse", "脉搏", { suffix: "次/分" }),
        field("respiratoryRate", "呼吸频率", { suffix: "次/分" }),
        field("systolicPressure", "收缩压"), field("diastolicPressure", "舒张压"),
        field("oxygenSaturation", "血氧饱和度", { suffix: "%" }),
        field("symptoms", "症状", { type: "textarea", full: true }),
        field("destinationCode", "患者去向编码"),
      ]);
    }
    if (resource === "fever-patients") {
      return commonFields.concat(symptomFields, [
        field("visitType", "就诊类型", { type: "select", required: true, options: [["12", "首诊"], ["13", "复诊"]] }),
        field("fromRiskArea", "来自风险地区", { type: "checkbox" }),
        field("healthCodeColor", "健康码颜色"),
      ]);
    }
    return commonFields.concat(symptomFields, [
      field("occupation", "职业"), field("workplace", "工作单位", { type: "textarea", full: true }),
      field("vectorBiteExposure", "媒介叮咬暴露", { type: "checkbox" }),
      field("maskWorn", "佩戴口罩", { type: "checkbox" }),
    ]);
  }

  // esc 执行相关，并保持调用方约定的输入、输出和错误边界。
  function esc(value) {
    return String(value ?? "").replace(/[&<>"']/g, (char) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char]));
  }

  // boolValue 执行相关，并保持调用方约定的输入、输出和错误边界。
  function boolValue(value) {
    return value === true || value === 1 || value === "1" || value === "true";
  }

  // display 执行相关，并保持调用方约定的输入、输出和错误边界。
  function display(value) {
    return value === null || value === undefined || String(value).trim() === "" ? "—" : String(value);
  }

  class EmisRegistrationPage extends HTMLElement {
    // connectedCallback 执行相关，并保持调用方约定的输入、输出和错误边界。
    connectedCallback() {
      if (this.initialized) return;
      this.initialized = true;
      this.resource = this.dataset.resource;
      this.config = resourceConfig[this.resource];
      this.projectSelect = this.querySelector("[data-registration-project]");
      this.page = 1;
      this.pageSize = 15;
      this.rows = [];
      this.total = 0;
      this.render();
      this.bindEvents();
      this.syncProjectState();
      this.load();
    }

    // render 根据登记资源配置和当前项目选择构建完整页面结构。
    render() {
      const projectSelect = this.projectSelect;
      this.innerHTML = `
        <section class="resource-heading registration-heading">
          <div>
            <p class="resource-eyebrow">EMIS REGISTRATION / ${esc(this.resource)}</p>
            <h1>${esc(this.dataset.title)}</h1>
            <p>${esc(this.dataset.description)}</p>
          </div>
          <div class="resource-heading-actions">
            <span class="resource-permission-note"><i data-lucide="shield-check" width="14" height="14"></i><span data-permission-label>仅可查看</span></span>
            <button class="resource-primary-button" type="button" data-action="create"><i data-lucide="plus" width="16" height="16"></i>新增登记</button>
          </div>
        </section>
        <section class="registration-toolbar" aria-label="登记列表筛选">
          <div class="registration-project-scope"><span class="registration-toolbar-label">当前项目</span><span data-project-slot></span></div>
          <form class="registration-filter" data-registration-filter>
            <span class="registration-date-range" data-filter-dates>
              <input type="date" data-filter-start aria-label="开始日期" title="开始日期" />
              <span>至</span>
              <input type="date" data-filter-end aria-label="结束日期" title="结束日期" />
            </span>
            <input type="search" data-filter-condition placeholder="搜索姓名、证件号或就诊卡" aria-label="搜索登记记录" />
            <span data-filter-extra></span>
            <button class="resource-primary-button registration-query-button" type="submit"><i data-lucide="search" width="15" height="15"></i>查询</button>
            <button class="resource-secondary-button registration-reset-button" type="button" data-action="reset">重置</button>
          </form>
          <div class="registration-toolbar-meta"><span data-total>0 条记录</span><button class="resource-refresh-button" type="button" data-action="refresh" title="刷新数据" aria-label="刷新数据"><i data-lucide="refresh-cw" width="16" height="16"></i></button></div>
        </section>
        <section class="resource-table-panel registration-table-panel">
          <div class="resource-table-wrap"><table class="resource-table registration-table"><thead><tr data-table-head></tr></thead><tbody data-table-body></tbody></table></div>
          <div class="registration-empty" data-empty hidden><i data-lucide="clipboard-list" width="30" height="30"></i><strong data-empty-title>暂无登记记录</strong><span data-empty-description>调整筛选条件后重新查询。</span></div>
        </section>
        <nav class="registration-pagination" aria-label="登记列表分页"><button class="resource-page-button" type="button" data-action="previous" aria-label="上一页" title="上一页"><i data-lucide="chevron-left" width="16" height="16"></i></button><span data-page-label>第 1 / 1 页</span><button class="resource-page-button" type="button" data-action="next" aria-label="下一页" title="下一页"><i data-lucide="chevron-right" width="16" height="16"></i></button></nav>
        <div class="registration-drawer-backdrop" data-drawer-backdrop hidden><aside class="registration-drawer" role="dialog" aria-modal="true" aria-labelledby="registration-drawer-title"><div class="resource-drawer-header"><div><p class="resource-eyebrow" data-drawer-eyebrow>REGISTRATION FORM</p><h2 id="registration-drawer-title" data-drawer-title>新增登记</h2></div><button class="resource-icon-button" type="button" data-action="close" title="关闭" aria-label="关闭"><i data-lucide="x" width="18" height="18"></i></button></div><form class="registration-form" data-registration-form><div data-form-fields></div><p class="resource-form-error" data-form-error hidden></p><div class="resource-form-actions"><button class="resource-secondary-button" type="button" data-action="close">取消</button><button class="resource-primary-button" type="submit" data-form-submit><i data-lucide="save" width="16" height="16"></i>保存</button></div></form></aside></div>
      `;
      this.querySelector("[data-project-slot]").append(projectSelect);
      this.renderFilterExtras();
      this.renderTableHead();
      window.lucide?.createIcons();
    }

    // renderFilterExtras 渲染筛选，并保持调用方约定的输入、输出和错误边界。
    renderFilterExtras() {
      const target = this.querySelector("[data-filter-extra]");
      const filters = this.config.filters || [];
      if (filters.includes("vaccineType")) {
        target.insertAdjacentHTML("beforeend", `<select data-filter-vaccine-type aria-label="注射类型"><option value="">注射类型</option><option value="1">疫苗</option><option value="2">免疫球蛋白</option><option value="3">抗血清</option></select>`);
      }
      if (filters.includes("visitType")) {
        target.insertAdjacentHTML("beforeend", `<select data-filter-visit-type aria-label="就诊类型"><option value="">就诊类型</option><option value="12">首诊</option><option value="13">复诊</option></select>`);
      }
      if (filters.includes("treatmentCount")) {
        target.insertAdjacentHTML("beforeend", `<input type="search" data-filter-treatment-count placeholder="治疗次数编码" aria-label="治疗次数编码" />`);
      }
      if (filters.includes("destination")) {
        target.insertAdjacentHTML("beforeend", `<input type="search" data-filter-destination placeholder="患者去向编码" aria-label="患者去向编码" />`);
      }
      if (filters.includes("triageDestination")) {
        target.insertAdjacentHTML("beforeend", `<input type="search" data-filter-triage-destination placeholder="分诊去向编码" aria-label="分诊去向编码" />`);
      }
    }

    // renderTableHead 渲染表格，并保持调用方约定的输入、输出和错误边界。
    renderTableHead() {
      const head = this.querySelector("[data-table-head]");
      head.innerHTML = "";
      for (const [, label] of this.config.columns) {
        const th = document.createElement("th");
        th.textContent = label;
        head.append(th);
      }
      if (this.config.actions.length) {
        const th = document.createElement("th");
        th.className = "resource-actions-heading";
        th.textContent = "操作";
        head.append(th);
      }
    }

    // bindEvents 绑定相关，并保持调用方约定的输入、输出和错误边界。
    bindEvents() {
      this.projectSelect.addEventListener("change", () => {
        this.page = 1;
        const url = new URL(window.location.href);
        url.searchParams.set("project_id", this.projectSelect.value);
        window.history.replaceState(window.history.state, "", url.pathname + url.search);
        this.syncProjectState();
        this.load();
      });
      this.querySelector("[data-registration-filter]").addEventListener("submit", (event) => {
        event.preventDefault();
        this.page = 1;
        this.load();
      });
      this.addEventListener("click", (event) => {
        const control = event.target.closest("[data-action]");
        if (!control || !this.contains(control)) return;
        const action = control.dataset.action;
        if (action === "create") this.openEditor();
        if (action === "edit") this.openEditor(this.findRow(control.dataset.id));
        if (action === "delete") this.deleteRow(control.dataset.id);
        if (action === "vaccination") this.openVaccination(this.findRow(control.dataset.id));
        if (action === "epidemiology") this.openEpidemiology(this.findRow(control.dataset.id));
        if (action === "refresh") this.load();
        if (action === "reset") this.resetFilters();
        if (action === "previous" && this.page > 1) { this.page -= 1; this.load(); }
        if (action === "next" && this.page < this.pageCount()) { this.page += 1; this.load(); }
        if (action === "close") this.closeDrawer();
      });
      this.querySelector("[data-registration-form]").addEventListener("submit", (event) => {
        event.preventDefault();
        this.saveForm();
      });
      this.querySelector("[data-drawer-backdrop]").addEventListener("click", (event) => {
        if (event.target === event.currentTarget) this.closeDrawer();
      });
    }

    // syncProjectState 同步状态，并保持调用方约定的输入、输出和错误边界。
    syncProjectState() {
      const option = this.projectSelect.selectedOptions[0];
      const permissions = {
        create: option?.dataset.canCreate === "true" && this.dataset.canCreate !== "false",
        update: option?.dataset.canUpdate === "true" && this.dataset.canUpdate !== "false",
        delete: option?.dataset.canDelete === "true" && this.dataset.canDelete !== "false",
      };
      this.permissions = permissions;
      const create = this.querySelector('[data-action="create"]');
      create.hidden = this.resource === "dog-vaccinations" || !permissions.create;
      this.querySelector("[data-permission-label]").textContent = permissions.create || permissions.update || permissions.delete ? "可维护" : "仅可查看";
      for (const link of document.querySelectorAll('a[href^="/registration/"]')) {
        const linkURL = new URL(link.href, window.location.href);
        linkURL.searchParams.set("project_id", this.projectSelect.value);
        link.href = linkURL.pathname + linkURL.search;
      }
    }

    // resetFilters 重置相关，并保持调用方约定的输入、输出和错误边界。
    resetFilters() {
      this.querySelectorAll("[data-registration-filter] input").forEach((input) => { input.value = ""; });
      this.querySelectorAll("[data-registration-filter] select").forEach((select) => { select.value = ""; });
      this.page = 1;
      this.load();
    }

    // queryParams 执行查询，并保持调用方约定的输入、输出和错误边界。
    queryParams() {
      const params = new URLSearchParams({ pageNum: String(this.page), pageSize: String(this.pageSize) });
      // value 执行相关，并保持调用方约定的输入、输出和错误边界。
      const value = (selector) => this.querySelector(selector)?.value.trim() || "";
      const start = value("[data-filter-start]");
      const end = value("[data-filter-end]");
      const condition = value("[data-filter-condition]");
      if (start) params.set("startDate", start);
      if (end) params.set("endDate", end);
      if (condition) params.set("condition", condition);
      const mappings = [
        ["[data-filter-vaccine-type]", "vaccineType"], ["[data-filter-visit-type]", "visitType"],
        ["[data-filter-treatment-count]", "treatmentCount"], ["[data-filter-destination]", "triageDestination"],
        ["[data-filter-triage-destination]", "triageDestination"],
      ];
      for (const [selector, key] of mappings) {
        const item = value(selector);
        if (item) params.set(key, item);
      }
      return params;
    }

    // apiURL 使用当前项目和资源类型生成登记接口地址，所有动态路径段都先进行 URL 编码。
    apiURL(id = "", subresource = "") {
      let path = `/api/v1/projects/${encodeURIComponent(this.projectSelect.value)}/registrations/${this.resource}`;
      if (id) path += `/${encodeURIComponent(id)}`;
      if (subresource) path += `/${subresource}`;
      return path;
    }

    // request 统一发送同源 JSON 请求；登录失效时跳转登录页，并把非成功响应转换为可展示错误。
    async request(url, options = {}, allowNotFound = false) {
      const headers = { Accept: "application/json", ...(options.body ? { "Content-Type": "application/json" } : {}), ...(options.headers || {}) };
      const response = await fetch(url, { credentials: "same-origin", ...options, headers });
      if (response.status === 401) {
        window.location.assign(`/login?redirect=${encodeURIComponent(window.location.pathname + window.location.search)}`);
        throw new Error("登录已失效");
      }
      if (allowNotFound && response.status === 404) return null;
      let body = null;
      if (response.status !== 204) {
        try { body = await response.json(); } catch (_error) { body = null; }
      }
      if (!response.ok || (body && body.code && body.code !== 200)) {
        throw new Error(body?.message || body?.msg || `请求失败（${response.status}）`);
      }
      return body;
    }

    // load 请求当前筛选条件下的登记列表，更新分页数据并在结束时恢复忙碌状态。
    async load() {
      if (!this.projectSelect.value) {
        this.rows = [];
        this.total = 0;
        this.renderRows();
        return;
      }
      this.setBusy(true);
      try {
        const body = await this.request(`${this.apiURL()}?${this.queryParams().toString()}`);
        this.rows = Array.isArray(body?.data) ? body.data : [];
        this.total = Number(body?.total ?? body?.page?.total ?? 0);
        this.renderRows();
      } catch (error) {
        this.rows = [];
        this.total = 0;
        this.renderRows();
        this.showError(error.message || "列表加载失败");
      } finally {
        this.setBusy(false);
      }
    }

    // setBusy 设置相关，并保持调用方约定的输入、输出和错误边界。
    setBusy(busy) {
      this.classList.toggle("is-loading", busy);
      const refresh = this.querySelector('[data-action="refresh"]');
      if (refresh) refresh.disabled = busy;
    }

    // renderRows 渲染相关，并保持调用方约定的输入、输出和错误边界。
    renderRows() {
      const body = this.querySelector("[data-table-body]");
      body.innerHTML = "";
      const empty = this.querySelector("[data-empty]");
      empty.hidden = this.rows.length !== 0;
      if (this.rows.length === 0) {
        this.querySelector("[data-empty-title]").textContent = this.total === 0 ? "暂无登记记录" : "当前页暂无记录";
        this.querySelector("[data-empty-description]").textContent = this.total === 0 ? "当前项目没有匹配数据，或账号暂无行级数据范围。" : "请切换分页或调整筛选条件。";
      }
      for (const row of this.rows) {
        const tr = document.createElement("tr");
        for (const [key] of this.config.columns) {
          const td = document.createElement("td");
          td.textContent = this.formatCell(row, key);
          tr.append(td);
        }
        if (this.config.actions.length) tr.append(this.actionCell(row));
        body.append(tr);
      }
      this.querySelector("[data-total]").textContent = `${this.total} 条记录`;
      const pages = this.pageCount();
      this.querySelector("[data-page-label]").textContent = `第 ${this.page} / ${pages} 页`;
      this.querySelector('[data-action="previous"]').disabled = this.page <= 1;
      this.querySelector('[data-action="next"]').disabled = this.page >= pages;
      window.lucide?.createIcons();
    }

    // actionCell 执行操作，并保持调用方约定的输入、输出和错误边界。
    actionCell(row) {
      const td = document.createElement("td");
      td.className = "resource-actions-cell";
      const wrap = document.createElement("div");
      wrap.className = "resource-row-actions registration-row-actions";
      for (const action of this.config.actions) {
        const allowed = action === "edit" ? this.permissions.update : action === "delete" ? this.permissions.delete : action === "epidemiology" ? this.permissions.update : action === "vaccination" ? this.permissions.create : false;
        if (!allowed) continue;
        const button = document.createElement("button");
        button.type = "button";
        button.className = `resource-icon-button ${action === "delete" ? "danger" : ""}`;
        button.dataset.action = action;
        button.dataset.id = String(row.id);
        const labels = { edit: "编辑", delete: "删除", vaccination: "注射疫苗", epidemiology: "流行病学调查" };
        const icons = { edit: "pencil", delete: "trash-2", vaccination: "syringe", epidemiology: "clipboard-pen-line" };
        button.title = labels[action];
        button.setAttribute("aria-label", labels[action]);
        button.innerHTML = `<i data-lucide="${icons[action]}" width="15" height="15"></i>`;
        wrap.append(button);
      }
      td.append(wrap);
      return td;
    }

    // formatCell 格式化相关，并保持调用方约定的输入、输出和错误边界。
    formatCell(row, key) {
      if (key === "bloodPressure") return `${display(row.systolicPressure)}/${display(row.diastolicPressure)}`;
      if (["bodyPain", "similarSymptomExposure", "similarCaseContact", "recentTravelAbroad", "poultryContact", "suspectedInfectious", "fromRiskArea", "vectorBiteExposure", "maskWorn"].includes(key)) return boolValue(row[key]) ? "是" : "否";
      if (["respiratorySymptoms", "gastrointestinalSymptoms", "otherSymptoms"].includes(key)) return Array.isArray(row[key]) ? row[key].join(", ") : display(row[key]);
      if (key === "vaccineType") return ({ "1": "疫苗", "2": "免疫球蛋白", "3": "抗血清" })[row[key]] || display(row[key]);
      if (key === "sexCode") return ({ "0": "男", "1": "女" })[row[key]] || display(row[key]);
      if (key === "age") return row.age ? `${row.age}${({ "0": "岁", "1": "月", "2": "天" })[row.ageUnit] || ""}` : "—";
      if (key === "temperature") return row.temperature ? `${row.temperature} ℃` : "—";
      if (key === "oxygenSaturation") return row.oxygenSaturation ? `${row.oxygenSaturation} %` : "—";
      if (key === "pulse") return row.pulse ? `${row.pulse} 次/分` : "—";
      if (key === "visitType") return ({ "12": "首诊", "13": "复诊" })[row[key]] || display(row[key]);
      if (key === "exposureGrade") return ({ "1": "一级", "2": "二级", "3": "三级" })[row[key]] || display(row[key]);
      if (key === "phone" || key === "identityNumber") return row[key] ? this.maskSensitive(row[key]) : "—";
      return display(row[key]);
    }

    // maskSensitive 脱敏相关，并保持调用方约定的输入、输出和错误边界。
    maskSensitive(value) {
      const text = String(value);
      if (text.length <= 4) return text;
      return `${text.slice(0, 3)}${"•".repeat(Math.min(6, text.length - 4))}${text.slice(-2)}`;
    }

    // pageCount 处理数量页面请求，并组织渲染或表单操作所需的数据。
    pageCount() { return Math.max(1, Math.ceil(this.total / this.pageSize)); }

    // findRow 查找相关，并保持调用方约定的输入、输出和错误边界。
    findRow(id) { return this.rows.find((row) => String(row.id) === String(id)); }

    // openEditor 打开相关，并保持调用方约定的输入、输出和错误边界。
    openEditor(row = null) {
      this.currentKind = "registration";
      this.currentRow = row;
      this.currentFields = formFields(this.resource, this.currentKind);
      this.currentValues = row || { status: "ACTIVE", registeredAt: new Date().toISOString().slice(0, 16) };
      this.currentSubmit = (values) => this.submitRegistration(values);
      this.openDrawer(row ? `编辑${this.config.title}` : `新增${this.config.title}`);
    }

    // openVaccination 打开犬伤注射，并保持调用方约定的输入、输出和错误边界。
    openVaccination(row) {
      if (!row) return;
      this.currentKind = "vaccination";
      this.currentRow = row;
      this.currentFields = formFields(this.resource, this.currentKind);
      this.currentValues = { dogInjuryId: row.id, vaccinationDate: new Date().toISOString().slice(0, 10), vaccineType: "1", nurseName: "" };
      this.currentSubmit = (values) => this.submitVaccination(values, row.id);
      this.openDrawer("登记犬伤注射");
    }

    // openEpidemiology 打开相关，并保持调用方约定的输入、输出和错误边界。
    async openEpidemiology(row) {
      if (!row) return;
      this.currentKind = "epidemiology";
      this.currentRow = row;
      this.currentFields = formFields(this.resource, this.currentKind);
      this.currentValues = { patientName: row.patientName, temperature: row.temperature, phone: row.phone, currentAddress: row.currentAddress, householdAddress: row.householdAddress };
      this.currentSubmit = (values) => this.submitEpidemiology(values, row.id);
      this.openDrawer("流行病学调查");
      try {
        const body = await this.request(`${this.apiURL(row.id, "epidemiology")}`, {}, true);
        if (body?.data) this.currentValues = { ...this.currentValues, ...body.data };
        this.renderFormFields();
      } catch (error) {
        this.showError(error.message || "流行病学调查加载失败");
      }
    }

    // openDrawer 打开相关，并保持调用方约定的输入、输出和错误边界。
    openDrawer(title) {
      this.querySelector("[data-drawer-title]").textContent = title;
      this.querySelector("[data-drawer-backdrop]").hidden = false;
      this.querySelector("[data-form-error]").hidden = true;
      this.renderFormFields();
      window.lucide?.createIcons();
      this.querySelector("[data-drawer-backdrop]").classList.add("is-open");
    }

    // renderFormFields 渲染表单，并保持调用方约定的输入、输出和错误边界。
    renderFormFields() {
      const target = this.querySelector("[data-form-fields]");
      target.innerHTML = "";
      let section = "";
      let sectionTarget = null;
      for (const definition of this.currentFields) {
        if (definition.section !== section) {
          section = definition.section;
          sectionTarget = document.createElement("fieldset");
          sectionTarget.className = "registration-form-section";
          const legend = document.createElement("legend");
          legend.textContent = section;
          sectionTarget.append(legend);
          const grid = document.createElement("div");
          grid.className = "registration-form-grid";
          sectionTarget.append(grid);
          target.append(sectionTarget);
          sectionTarget = grid;
        }
        sectionTarget.insertAdjacentHTML("beforeend", this.fieldHTML(definition));
      }
      for (const definition of this.currentFields) {
        const input = this.querySelector(`[data-registration-field="${definition.key}"]`);
        if (!input) continue;
        const value = this.currentValues?.[definition.key];
        if (definition.type === "checkbox") input.checked = boolValue(value);
        else input.value = this.inputValue(value, definition.type);
      }
      window.lucide?.createIcons();
    }

    // fieldHTML 执行字段页面内容，并保持调用方约定的输入、输出和错误边界。
    fieldHTML(definition) {
      const required = definition.required ? " required" : "";
      const full = definition.full ? " is-full" : "";
      if (definition.type === "checkbox") {
        return `<label class="registration-check-field${full}"><input type="checkbox" data-registration-field="${esc(definition.key)}" name="${esc(definition.key)}" /><span>${esc(definition.label)}</span></label>`;
      }
      let control;
      if (definition.type === "textarea") {
        control = `<textarea data-registration-field="${esc(definition.key)}" name="${esc(definition.key)}" rows="3" placeholder="${esc(definition.placeholder || "")}"${required}></textarea>`;
      } else if (definition.type === "select") {
        control = `<select data-registration-field="${esc(definition.key)}" name="${esc(definition.key)}"${required}>${(definition.options || []).map(([value, label]) => `<option value="${esc(value)}">${esc(label)}</option>`).join("")}</select>`;
      } else {
        control = `<input data-registration-field="${esc(definition.key)}" name="${esc(definition.key)}" type="${esc(definition.type || "text")}" placeholder="${esc(definition.placeholder || "")}"${required} />`;
      }
      return `<label class="registration-field${full}"><span>${esc(definition.label)}${definition.required ? " *" : ""}</span><span class="registration-field-control">${control}${definition.suffix ? `<em>${esc(definition.suffix)}</em>` : ""}</span></label>`;
    }

    // inputValue 执行输入，并保持调用方约定的输入、输出和错误边界。
    inputValue(value, type) {
      if (Array.isArray(value)) return value.join(",");
      if (!value) return "";
      if (type === "datetime-local") return String(value).replace(" ", "T").slice(0, 16);
      return String(value);
    }

    // collectForm 收集表单，并保持调用方约定的输入、输出和错误边界。
    collectForm() {
      const values = {};
      for (const definition of this.currentFields) {
        const input = this.querySelector(`[data-registration-field="${definition.key}"]`);
        if (!input) continue;
        if (definition.type === "checkbox") values[definition.key] = input.checked;
        else if (["respiratorySymptoms", "gastrointestinalSymptoms", "otherSymptoms", "recentCovidSymptoms"].includes(definition.key)) values[definition.key] = input.value.split(",").map((item) => item.trim()).filter(Boolean);
        else values[definition.key] = definition.type === "datetime-local" ? input.value.replace("T", " ") + (input.value.length === 16 ? ":00" : "") : input.value.trim();
      }
      return values;
    }

    // saveForm 先校验动态必填字段，再锁定表单并调用当前资源提交器；成功后关闭抽屉并刷新列表。
    async saveForm() {
      const values = this.collectForm();
      const missing = this.currentFields.find((definition) => definition.required && (Array.isArray(values[definition.key]) ? values[definition.key].length === 0 : !String(values[definition.key] || "").trim()));
      if (missing) {
        this.showFormError(`请填写${missing.label}`);
        return;
      }
      this.setFormBusy(true);
      try {
        await this.currentSubmit(values);
        this.closeDrawer();
        this.showToast("保存成功");
        await this.load();
      } catch (error) {
        this.showFormError(error.message || "保存失败");
      } finally {
        this.setFormBusy(false);
      }
    }

    // submitRegistration 提交登记，并保持调用方约定的输入、输出和错误边界。
    async submitRegistration(values) {
      const id = this.currentRow?.id;
      const url = this.apiURL(id);
      await this.request(url, { method: id ? "PUT" : "POST", body: JSON.stringify(values) });
    }

    // submitVaccination 提交犬伤注射，并保持调用方约定的输入、输出和错误边界。
    async submitVaccination(values, injuryID) {
      delete values.dogInjuryId;
      await this.request(this.apiURL(injuryID, "vaccinations"), { method: "POST", body: JSON.stringify(values) });
    }

    // submitEpidemiology 更新发热登记关联的流行病学调查，关联标识由路径提供，不重复写入请求体。
    async submitEpidemiology(values, feverID) {
      delete values.feverRegistrationId;
      await this.request(this.apiURL(feverID, "epidemiology"), { method: "PUT", body: JSON.stringify(values) });
    }

    // deleteRow 删除相关，并保持调用方约定的输入、输出和错误边界。
    async deleteRow(id) {
      if (!id || !window.confirm("确认删除这条登记记录吗？")) return;
      try {
        await this.request(this.apiURL(id), { method: "DELETE" });
        this.showToast("删除成功");
        if (this.rows.length === 1 && this.page > 1) this.page -= 1;
        await this.load();
      } catch (error) {
        this.showError(error.message || "删除失败");
      }
    }

    // setFormBusy 设置表单，并保持调用方约定的输入、输出和错误边界。
    setFormBusy(busy) {
      const form = this.querySelector("[data-registration-form]");
      form.setAttribute("aria-busy", String(busy));
      form.querySelectorAll("button, input, select, textarea").forEach((control) => { control.disabled = busy; });
    }

    // closeDrawer 关闭相关，并保持调用方约定的输入、输出和错误边界。
    closeDrawer() {
      const backdrop = this.querySelector("[data-drawer-backdrop]");
      if (!backdrop) return;
      backdrop.classList.remove("is-open");
      backdrop.hidden = true;
    }

    // showFormError 显示表单错误，并保持调用方约定的输入、输出和错误边界。
    showFormError(message) {
      const error = this.querySelector("[data-form-error]");
      error.textContent = message;
      error.hidden = false;
    }

    // showToast 显示相关，并保持调用方约定的输入、输出和错误边界。
    showToast(message, tone = "success") {
      if (window.EMISUI?.showToast) window.EMISUI.showToast(message, tone);
      else window.alert(message);
    }

    // showError 显示错误，并保持调用方约定的输入、输出和错误边界。
    showError(message) {
      this.showToast(message, "error");
    }
  }

  if (!customElements.get("emis-registration-page")) customElements.define("emis-registration-page", EmisRegistrationPage);
})();
