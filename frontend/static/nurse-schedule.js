(() => {
  const pad = (value) => String(value).padStart(2, "0");
  const formatDate = (date) => `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
  const cloneDate = (date) => new Date(date.getFullYear(), date.getMonth(), date.getDate());
  const addDays = (date, amount) => {
    const result = cloneDate(date);
    result.setDate(result.getDate() + amount);
    return result;
  };
  const mondayOf = (date) => addDays(date, -((date.getDay() + 6) % 7));
  const unwrap = async (response) => {
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) throw Object.assign(new Error(payload.message || "请求失败"), { status: response.status, payload });
    return payload.data || {};
  };

  const initSchedule = (root) => {
    if (root.dataset.scheduleReady === "true") return;
    root.dataset.scheduleReady = "true";
    const projectId = Number(root.dataset.projectId || 0);
    const canUpdate = root.dataset.canUpdate === "true";
    if (!projectId) return;

    const refs = {
      period: root.querySelector("[data-schedule-period]"),
      staffCount: root.querySelector("[data-schedule-staff-count]"),
      previous: root.querySelector("[data-schedule-previous]"),
      next: root.querySelector("[data-schedule-next]"),
      today: root.querySelector("[data-schedule-today]"),
      modes: [...root.querySelectorAll("[data-schedule-mode]")],
      search: root.querySelector("[data-schedule-search]"),
      hierarchy: root.querySelector("[data-schedule-hierarchy]"),
      refresh: root.querySelector("[data-schedule-refresh]"),
      save: root.querySelector("[data-schedule-save]"),
      assigned: root.querySelector("[data-schedule-assigned]"),
      night: root.querySelector("[data-schedule-night]"),
      off: root.querySelector("[data-schedule-off]"),
      warnings: root.querySelector("[data-schedule-warnings]"),
      legend: root.querySelector("[data-schedule-legend]"),
      table: root.querySelector("[data-schedule-table]"),
      status: root.querySelector("[data-schedule-status]"),
      updated: root.querySelector("[data-schedule-updated]"),
    };
    const state = { mode: "7", anchor: cloneDate(new Date()), dates: [], shifts: [], rows: [], loading: false, dirty: false };

    const setStatus = (message, tone = "ready") => {
      refs.status.className = `is-${tone}`;
      refs.status.lastChild.textContent = message;
    };

    const currentDates = () => {
      if (state.mode === "month") {
        const first = new Date(state.anchor.getFullYear(), state.anchor.getMonth(), 1);
        const last = new Date(state.anchor.getFullYear(), state.anchor.getMonth() + 1, 0);
        return Array.from({ length: last.getDate() }, (_, index) => formatDate(addDays(first, index)));
      }
      const start = mondayOf(state.anchor);
      const length = Number(state.mode);
      return Array.from({ length }, (_, index) => formatDate(addDays(start, index)));
    };

    const updatePeriodLabel = () => {
      const first = state.dates[0];
      const last = state.dates[state.dates.length - 1];
      refs.period.textContent = state.mode === "month" ? `${first.slice(0, 7).replace("-", "年")}月` : `${first} 至 ${last}`;
    };

    const shiftById = (id) => state.shifts.find((shift) => Number(shift.banciId) === Number(id));
    const applyShiftStyle = (select, shiftId) => {
      const shift = shiftById(shiftId);
      select.style.setProperty("--shift-bg", shift?.bjColor || "transparent");
      select.style.setProperty("--shift-ink", shift?.qjColor || "#90a0b4");
      select.classList.toggle("has-shift", Boolean(shift));
    };

    const renderLegend = () => {
      refs.legend.replaceChildren();
      state.shifts.slice(0, 8).forEach((shift) => {
        const item = document.createElement("span");
        const swatch = document.createElement("i");
        swatch.style.background = shift.bjColor;
        swatch.style.color = shift.qjColor;
        item.append(swatch, document.createTextNode(shift.banciName));
        refs.legend.append(item);
      });
      if (!state.shifts.length) refs.legend.textContent = "暂无可用班次";
    };

    const filteredRows = () => {
      const keyword = refs.search.value.trim().toLowerCase();
      const hierarchy = refs.hierarchy.value;
      return state.rows.filter((row) => {
        const matchesKeyword = !keyword || [row.empname, row.empid, row.cengji].some((value) => String(value || "").toLowerCase().includes(keyword));
        return matchesKeyword && (!hierarchy || row.cengji === hierarchy);
      });
    };

    const updateSummary = () => {
      let assigned = 0;
      let night = 0;
      let off = 0;
      let warnings = 0;
      state.rows.forEach((row) => {
        let consecutive = 0;
        let warned = false;
        state.dates.forEach((date) => {
          const shift = shiftById(row.paiban?.[date]);
          if (shift) {
            assigned += 1;
            consecutive += 1;
            if (String(shift.banciName).includes("夜")) night += 1;
            if (consecutive > 6 && !warned) {
              warnings += 1;
              warned = true;
            }
          } else {
            off += 1;
            consecutive = 0;
            warned = false;
          }
        });
      });
      refs.assigned.textContent = String(assigned);
      refs.night.textContent = String(night);
      refs.off.textContent = String(off);
      refs.warnings.textContent = String(warnings);
      refs.warnings.parentElement.classList.toggle("has-warning", warnings > 0);
    };

    const renderTable = () => {
      const rows = filteredRows();
      refs.staffCount.textContent = `${rows.length} 名护理人员`;
      refs.table.replaceChildren();
      if (!state.rows.length) {
        const empty = document.createElement("div");
        empty.className = "schedule-empty";
        empty.innerHTML = '<i data-lucide="users" aria-hidden="true"></i><strong>当前项目没有排班人员</strong><span>请先在人员维护中分配护理人员</span>';
        refs.table.append(empty);
        window.lucide?.createIcons();
        return;
      }
      if (!rows.length) {
        const empty = document.createElement("div");
        empty.className = "schedule-empty";
        empty.innerHTML = '<i data-lucide="search-x" aria-hidden="true"></i><strong>没有匹配的护理人员</strong><span>请调整搜索词或人员层级</span>';
        refs.table.append(empty);
        window.lucide?.createIcons();
        return;
      }
      const table = document.createElement("table");
      table.className = "schedule-table";
      const thead = document.createElement("thead");
      const header = document.createElement("tr");
      const nameHeader = document.createElement("th");
      nameHeader.className = "schedule-staff-column";
      nameHeader.textContent = "护理人员";
      const levelHeader = document.createElement("th");
      levelHeader.className = "schedule-level-column";
      levelHeader.textContent = "层级 / 工龄";
      header.append(nameHeader, levelHeader);
      const today = formatDate(new Date());
      state.dates.forEach((value) => {
        const date = new Date(`${value}T00:00:00`);
        const th = document.createElement("th");
        if ([0, 6].includes(date.getDay())) th.classList.add("is-weekend");
        if (value === today) th.classList.add("is-today");
        const weekday = new Intl.DateTimeFormat("zh-CN", { weekday: "short" }).format(date);
        th.innerHTML = `<span>${weekday}</span><strong>${pad(date.getMonth() + 1)}-${pad(date.getDate())}</strong>`;
        header.append(th);
      });
      thead.append(header);
      const tbody = document.createElement("tbody");
      rows.forEach((row) => {
        const tr = document.createElement("tr");
        const person = document.createElement("th");
        person.className = "schedule-staff-column";
        const avatar = document.createElement("span");
        avatar.textContent = String(row.empname || "?").trim().slice(0, 1);
        const identity = document.createElement("span");
        const name = document.createElement("strong");
        name.textContent = row.empname || "未命名";
        const employee = document.createElement("small");
        employee.textContent = row.empid || "无工号";
        identity.append(name, employee);
        person.append(avatar, identity);
        const level = document.createElement("td");
        level.className = "schedule-level-column";
        const hierarchy = document.createElement("strong");
        hierarchy.textContent = row.cengji || "未分层";
        const seniority = document.createElement("small");
        seniority.textContent = row.gongling || "—";
        level.append(hierarchy, seniority);
        tr.append(person, level);
        state.dates.forEach((date) => {
          const td = document.createElement("td");
          const select = document.createElement("select");
          select.className = "schedule-shift-select";
          select.disabled = !canUpdate;
          select.setAttribute("aria-label", `${row.empname} ${date} 班次`);
          const rest = document.createElement("option");
          rest.value = "";
          rest.textContent = "休";
          select.append(rest);
          state.shifts.forEach((shift) => {
            const option = document.createElement("option");
            option.value = String(shift.banciId);
            option.textContent = shift.banciName;
            select.append(option);
          });
          select.value = row.paiban?.[date] ? String(row.paiban[date]) : "";
          applyShiftStyle(select, select.value);
          select.addEventListener("change", () => {
            row.paiban[date] = select.value ? Number(select.value) : null;
            applyShiftStyle(select, select.value);
            state.dirty = true;
            refs.save.disabled = !canUpdate;
            setStatus("有未保存的排班调整", "dirty");
            updateSummary();
          });
          td.append(select);
          tr.append(td);
        });
        tbody.append(tr);
      });
      table.append(thead, tbody);
      refs.table.append(table);
      updateSummary();
    };

    const populateHierarchy = () => {
      const current = refs.hierarchy.value;
      const values = [...new Set(state.rows.map((row) => row.cengji).filter(Boolean))].sort((a, b) => a.localeCompare(b, "zh-CN"));
      refs.hierarchy.replaceChildren(new Option("全部层级", ""), ...values.map((value) => new Option(value, value)));
      refs.hierarchy.value = values.includes(current) ? current : "";
    };

    const load = async () => {
      if (state.loading) return;
      state.loading = true;
      state.dates = currentDates();
      updatePeriodLabel();
      refs.table.innerHTML = '<div class="schedule-loading" aria-label="排班加载中"><div></div><div></div><div></div><div></div><div></div></div>';
      refs.save.disabled = true;
      setStatus("正在加载排班数据", "loading");
      try {
        if (!state.shifts.length) {
          const shiftResponse = await fetch(`/api/v1/projects/${projectId}/personnel/jizhen-paiban-list?pageNum=1&pageSize=100&useflag=1`, { headers: { Accept: "application/json" } });
          const shiftData = await unwrap(shiftResponse);
          state.shifts = Array.isArray(shiftData.rows) ? shiftData.rows : [];
          renderLegend();
        }
        const params = new URLSearchParams({ weekDate: state.dates.join(",") });
        const response = await fetch(`/api/v1/projects/${projectId}/personnel/pai-ban-by-date?${params}`, { headers: { Accept: "application/json" } });
        const data = await unwrap(response);
        state.rows = Array.isArray(data.rows) ? data.rows : [];
        state.dates = Array.isArray(data.weekDates) && data.weekDates.length ? data.weekDates : state.dates;
        state.dirty = false;
        populateHierarchy();
        renderTable();
        refs.save.disabled = !canUpdate;
        setStatus(canUpdate ? "排班数据已同步" : "当前为只读排班", "ready");
        refs.updated.textContent = `更新于 ${new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }).format(new Date())}`;
      } catch (error) {
        const empty = document.createElement("div");
        empty.className = "schedule-empty is-error";
        empty.innerHTML = '<i data-lucide="cloud-off" aria-hidden="true"></i><strong>排班数据加载失败</strong><span>请检查项目权限或稍后重试</span>';
        refs.table.replaceChildren(empty);
        window.lucide?.createIcons();
        setStatus(error.status === 403 ? "没有当前项目的排班权限" : "排班服务暂不可用", "error");
      } finally {
        state.loading = false;
      }
    };

    const save = async () => {
      if (!canUpdate || !state.dirty || state.loading) return;
      refs.save.disabled = true;
      setStatus("正在保存排班", "loading");
      try {
        const response = await fetch(`/api/v1/projects/${projectId}/personnel/update-pai-ban-by-date`, {
          method: "PUT",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify({ weekDates: state.dates, rows: state.rows }),
        });
        const data = await unwrap(response);
        if (Array.isArray(data.rows)) state.rows = data.rows;
        state.dirty = false;
        renderTable();
        setStatus("排班已保存", "success");
        refs.updated.textContent = `保存于 ${new Intl.DateTimeFormat("zh-CN", { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }).format(new Date())}`;
      } catch (error) {
        setStatus(error.status === 409 ? "排班已被其他用户修改，请刷新后重试" : "排班保存失败", "error");
      } finally {
        refs.save.disabled = !canUpdate;
      }
    };

    const movePeriod = (direction) => {
      if (state.dirty && !window.confirm("当前排班尚未保存，确定切换周期吗？")) return;
      state.anchor = state.mode === "month"
        ? new Date(state.anchor.getFullYear(), state.anchor.getMonth() + direction, 1)
        : addDays(state.anchor, Number(state.mode) * direction);
      load();
    };

    refs.previous.addEventListener("click", () => movePeriod(-1));
    refs.next.addEventListener("click", () => movePeriod(1));
    refs.today.addEventListener("click", () => {
      if (state.dirty && !window.confirm("当前排班尚未保存，确定返回当前周期吗？")) return;
      state.anchor = cloneDate(new Date());
      load();
    });
    refs.modes.forEach((button) => button.addEventListener("click", () => {
      if (button.dataset.scheduleMode === state.mode) return;
      if (state.dirty && !window.confirm("当前排班尚未保存，确定切换周期吗？")) return;
      state.mode = button.dataset.scheduleMode;
      refs.modes.forEach((candidate) => {
        const active = candidate === button;
        candidate.classList.toggle("is-active", active);
        candidate.setAttribute("aria-selected", String(active));
      });
      load();
    }));
    refs.search.addEventListener("input", renderTable);
    refs.hierarchy.addEventListener("change", renderTable);
    refs.refresh.addEventListener("click", () => {
      if (!state.dirty || window.confirm("刷新会放弃未保存的排班调整，确定继续吗？")) load();
    });
    refs.save.addEventListener("click", save);
    window.addEventListener("beforeunload", (event) => {
      if (!state.dirty) return;
      event.preventDefault();
      event.returnValue = "";
    });
    load();
  };

  document.addEventListener("DOMContentLoaded", () => document.querySelectorAll("[data-nurse-schedule]").forEach(initSchedule));
})();
