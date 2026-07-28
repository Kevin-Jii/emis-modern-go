/**
 * 文件名称：notification-center.js
 * 功能说明：实现通知中心相关的浏览器交互、状态管理与请求处理。
 * Git 用户：Sigma <jeckwell@126.com>
 * 记录时间：2026-07-29 03:22:48 +0800
 */
(() => {
  const categoryMeta = {
    CRITICAL_VALUE: { label: "危急值提醒", icon: "activity", tone: "critical" },
    CONSULTATION: { label: "会诊提醒", icon: "users-round", tone: "consultation" },
    BED: { label: "床位提醒", icon: "bed-double", tone: "bed" },
    EXAM_COMPLETED: { label: "检查完成", icon: "scan-line", tone: "exam" },
    PENDING_REVIEW: { label: "待审核", icon: "clipboard-check", tone: "review" },
  };

  // createElement 创建相关，并保持调用方约定的输入、输出和错误边界。
  const createElement = (tag, className, text) => {
    const element = document.createElement(tag);
    if (className) element.className = className;
    if (text !== undefined) element.textContent = text;
    return element;
  };

  // formatTime 把通知时间转换为中文相对时间，超过一天时回退到固定月日时分格式。
  const formatTime = (value) => {
    const parsed = new Date(String(value || "").replace(" ", "T"));
    if (Number.isNaN(parsed.getTime())) return value || "";
    const elapsed = Date.now() - parsed.getTime();
    if (elapsed >= 0 && elapsed < 60_000) return "刚刚";
    if (elapsed >= 0 && elapsed < 3_600_000) return `${Math.floor(elapsed / 60_000)} 分钟前`;
    if (elapsed >= 0 && elapsed < 86_400_000) return `${Math.floor(elapsed / 3_600_000)} 小时前`;
    return new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }).format(parsed);
  };

  // initNotificationCenter 初始化单个通知中心实例，统一管理筛选、未读状态、网络降级和事件流刷新。
  const initNotificationCenter = (root) => {
    if (root.dataset.notificationReady === "true") return;
    root.dataset.notificationReady = "true";
    const trigger = root.querySelector("[data-notification-trigger]");
    const panel = root.querySelector("[data-notification-panel]");
    const close = root.querySelector("[data-notification-close]");
    const badge = root.querySelector("[data-notification-badge]");
    const list = root.querySelector("[data-notification-list]");
    const summaryText = root.querySelector("[data-notification-summary]");
    const connection = root.querySelector("[data-notification-connection]");
    const readAll = root.querySelector("[data-notification-read-all]");
    const category = root.querySelector("[data-notification-category]");
    const statusButtons = [...root.querySelectorAll("[data-notification-status]")];
    const state = { status: "unread", category: "", open: false, loading: false };

    // setOpen 设置打开，并保持调用方约定的输入、输出和错误边界。
    const setOpen = (open) => {
      state.open = open;
      panel.hidden = !open;
      trigger.setAttribute("aria-expanded", String(open));
      if (open) {
        refresh();
        window.requestAnimationFrame(() => close.focus());
      }
    };

    // renderSummary 渲染汇总，并保持调用方约定的输入、输出和错误边界。
    const renderSummary = (data = {}) => {
      const unread = Number(data.unreadTotal || 0);
      const critical = Number(data.criticalUnread || 0);
      badge.hidden = unread === 0;
      badge.textContent = unread > 99 ? "99+" : String(unread);
      trigger.classList.toggle("has-unread", unread > 0);
      trigger.classList.toggle("has-critical", critical > 0);
      trigger.setAttribute("aria-label", unread > 0 ? `消息中心，${unread} 条未读` : "消息中心，无未读消息");
      summaryText.textContent = unread > 0 ? `${unread} 条未读${critical > 0 ? `，其中 ${critical} 条紧急` : ""}` : "消息已全部处理";
      readAll.disabled = unread === 0;
    };

    // renderEmpty 渲染相关，并保持调用方约定的输入、输出和错误边界。
    const renderEmpty = (message, detail, icon = "inbox") => {
      list.replaceChildren();
      const empty = createElement("div", "notification-empty");
      const iconNode = createElement("i");
      iconNode.setAttribute("data-lucide", icon);
      iconNode.setAttribute("aria-hidden", "true");
      empty.append(iconNode, createElement("strong", "", message), createElement("span", "", detail));
      list.append(empty);
      window.lucide?.createIcons();
    };

    // renderRows 渲染相关，并保持调用方约定的输入、输出和错误边界。
    const renderRows = (rows) => {
      list.replaceChildren();
      if (!rows.length) {
        renderEmpty(state.status === "unread" ? "当前没有未读消息" : "当前没有消息", state.category ? "该类型暂无消息记录" : "新消息会在这里集中显示", "bell-off");
        return;
      }
      rows.forEach((row) => {
        const meta = categoryMeta[row.category] || { label: "系统通知", icon: "bell", tone: "info" };
        const item = createElement("button", `notification-item tone-${meta.tone}${row.read ? " is-read" : ""}`);
        item.type = "button";
        item.setAttribute("aria-label", `${meta.label}：${row.title}`);
        const iconWrap = createElement("span", "notification-item-icon");
        const icon = createElement("i");
        icon.setAttribute("data-lucide", meta.icon);
        icon.setAttribute("aria-hidden", "true");
        iconWrap.append(icon);
        const body = createElement("span", "notification-item-body");
        const itemMeta = createElement("span", "notification-item-meta");
        itemMeta.append(createElement("span", "", meta.label), createElement("time", "", formatTime(row.occurredAt)));
        body.append(itemMeta, createElement("strong", "", row.title));
        if (row.content) body.append(createElement("span", "notification-item-content", row.content));
        const stateNode = createElement("span", "notification-item-state", row.read ? "已读" : "未读");
        item.append(iconWrap, body, stateNode);
        item.addEventListener("click", async () => {
          if (!row.read) {
            try {
              const response = await fetch(`/api/v1/notifications/${row.notificationId}/read`, { method: "PUT", headers: { Accept: "application/json" } });
              if (!response.ok) throw new Error("read failed");
            } catch {
              connection.classList.add("is-offline");
              connection.lastChild.textContent = "通知状态同步失败";
              return;
            }
          }
          if (row.targetUrl && row.targetUrl.startsWith("/")) window.location.assign(row.targetUrl);
          else refresh();
        });
        list.append(item);
      });
      window.lucide?.createIcons();
    };

    // refresh 串行刷新通知摘要与列表；请求失败时保留当前页面功能，只把通知区域标记为离线。
    const refresh = async () => {
      if (state.loading) return;
      state.loading = true;
      try {
        const params = new URLSearchParams({ status: state.status, pageNum: "1", pageSize: "30" });
        if (state.category) params.set("category", state.category);
        const response = await fetch(`/api/v1/notifications?${params}`, { headers: { Accept: "application/json" } });
        if (!response.ok) throw new Error("notification fetch failed");
        const payload = await response.json();
        const data = payload.data || {};
        renderSummary(data);
        if (state.open) renderRows(Array.isArray(data.rows) ? data.rows : []);
        connection.classList.remove("is-offline");
        connection.lastChild.textContent = "实时通知已连接";
      } catch {
        connection.classList.add("is-offline");
        connection.lastChild.textContent = "通知服务暂不可用";
        if (state.open) renderEmpty("消息加载失败", "请稍后重试，当前页面工作不受影响", "cloud-off");
      } finally {
        state.loading = false;
      }
    };

    trigger.addEventListener("click", () => setOpen(!state.open));
    close.addEventListener("click", () => setOpen(false));
    document.addEventListener("click", (event) => {
      if (state.open && !root.contains(event.target)) setOpen(false);
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && state.open) {
        setOpen(false);
        trigger.focus();
      }
    });
    category.addEventListener("change", () => {
      state.category = category.value;
      refresh();
    });
    statusButtons.forEach((button) => button.addEventListener("click", () => {
      state.status = button.dataset.notificationStatus;
      statusButtons.forEach((candidate) => {
        const active = candidate === button;
        candidate.classList.toggle("is-active", active);
        candidate.setAttribute("aria-selected", String(active));
      });
      refresh();
    }));
    readAll.addEventListener("click", async () => {
      readAll.disabled = true;
      try {
        const response = await fetch("/api/v1/notifications/read-all", { method: "PUT", headers: { Accept: "application/json" } });
        if (!response.ok) throw new Error("read all failed");
        await refresh();
      } catch {
        readAll.disabled = false;
        connection.classList.add("is-offline");
        connection.lastChild.textContent = "全部已读操作失败";
      }
    });

    refresh();
    window.setInterval(refresh, 60_000);
    if ("EventSource" in window) {
      const stream = new EventSource("/api/v1/notifications/stream");
      stream.addEventListener("notification-summary", (event) => {
        try {
          renderSummary(JSON.parse(event.data));
          if (state.open) refresh();
        } catch {
          refresh();
        }
      });
      stream.addEventListener("open", () => {
        connection.classList.remove("is-offline");
        connection.lastChild.textContent = "实时通知已连接";
      });
      stream.addEventListener("error", () => {
        connection.classList.add("is-offline");
        connection.lastChild.textContent = "实时连接重试中";
      });
    }
  };

  document.addEventListener("DOMContentLoaded", () => document.querySelectorAll("[data-notification-center]").forEach(initNotificationCenter));
  document.addEventListener("htmx:afterSwap", () => document.querySelectorAll("[data-notification-center]").forEach(initNotificationCenter));
})();
