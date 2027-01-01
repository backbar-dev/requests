// Club mail is public demo activity. Fetch without the visitor's credentials.
// A page without an identity can check this app's signed-in landing path.
(() => {
  "use strict";
  const rail = document.querySelector("details.cm-mail");
  if (!rail) return;
  const body = rail.querySelector(".cm-body");
  const inbox = body.querySelector(".cm-inbox");
  const list = body.querySelector(".cm-list");
  const count = inbox.querySelector(".cm-count");
  const status = inbox.querySelector(".cm-status");
  const retry = inbox.querySelector(".cm-retry");
  const note = body.querySelector(".cm-note");
  const back = note.querySelector(".cm-back");
  const record = note.querySelector(".cm-record");
  const link = note.querySelector(".cm-link");
  const drawer = document.querySelector("#cm-drawer");
  const launch = document.querySelector("#cm-launch");
  const wide = matchMedia("(min-width: 75rem)");
  const start = inbox.querySelector(".cm-start");
  const heading = inbox.querySelector(".cm-heading");
  const apps = {requests: "Requests", bookings: "Bookings", register: "Register"};
  const id = /^[0-7][0-9A-HJKMNP-TV-Z]{25}$/;
  const date = new Intl.DateTimeFormat("en-AU", {
    timeZone: "Australia/Melbourne", day: "numeric", month: "short",
    hour: "numeric", minute: "2-digit"
  });

  function destination(app, item) {
    const {record, kind, comment} = item;
    if (typeof record !== "string" || !Number.isSafeInteger(item.at)) return;
    if (app === "bookings") {
      const n = Number(record);
      if (!/^[1-9][0-9]{0,15}$/.test(record) || !Number.isSafeInteger(n + 1)) return;
      if (kind === "saved" || kind === "cancelled") {
        return "https://bookings.demo.backbar.run/bookings?before=" + (n + 1) + "&notice=" + item.at + "#plan-" + record;
      }
    }
    if (!id.test(record)) return;
    if (app === "register") {
      if (kind === "loan" || kind === "returned") return "https://register.demo.backbar.run/loans/" + record;
      if (kind === "damage") return "https://register.demo.backbar.run/faults/" + record;
    }
    if (app === "requests") {
      const path = "https://requests.demo.backbar.run/requests/" + record + "?notice=" + item.at;
      if (kind === "request") return path;
      if (kind === "reply" && typeof comment === "string" && id.test(comment)) return path + "&reply=" + comment + "#comment-" + comment;
    }
  }

  function message(app, item) {
    const url = item && destination(app, item);
    if (!url || !["member", "admin"].includes(item.account) ||
        typeof item.subject !== "string" || !item.subject.trim() || item.subject.length > 200 ||
        typeof item.body !== "string" || !item.body.trim() || item.body.length > 600 ||
        typeof item.sample !== "boolean" || item.at <= 0 || item.at > 8640000000000000) throw new Error("Invalid club notice");
    return {
      key: [app, item.record, item.kind, item.comment || "", item.at].join("/"),
      app, url, subject: item.subject, text: item.body, account: item.account,
      source: apps[app] + (item.sample ? " · Example" : ""),
      at: item.at, record: item.record
    };
  }

  async function selectInbox(signal) {
    if (!start) return body.dataset.account;
    // Never follow a guest's redirect to sign-in. The ordinary link
    // remains available if this app cannot select either demo inbox.
    const path = start.getAttribute("href");
    if (!["/assets", "/bookings", "/requests"].includes(path)) return;
    try {
      const response = await fetch(path, {
        method: "HEAD", headers: {"X-Club-Inbox": "1", Accept: "application/json"},
        credentials: "same-origin", redirect: "error", mode: "same-origin",
        cache: "no-store", referrerPolicy: "no-referrer", signal
      });
      if (response.status === 204) return response.headers.get("X-Club-Inbox");
    } catch {
      // Offline, timed out or redirected.
    }
  }

  async function read(app, account, signal) {
    const response = await fetch("/club-mail/" + app, {
      credentials: "omit", redirect: "error", mode: "same-origin", cache: "no-store",
      referrerPolicy: "no-referrer", signal
    });
    if (response.status !== 200 || !/^application\/json(?:;|$)/i.test(response.headers.get("content-type") || "")) {
      throw new Error("No club mail");
    }
    const items = await response.json();
    if (!Array.isArray(items) || items.length > 20) throw new Error("Invalid mail list");
    return items.map(item => message(app, item)).filter(item => item.account === account);
  }

  let active, origin, position = 0, pending;
  function stamp(el, item) {
    el.dateTime = new Date(item.at).toISOString();
    el.textContent = date.format(item.at);
  }
  function show(item, button) {
    active = item.key;
    origin = button;
    position = body.scrollTop;
    note.dataset.app = item.app;
    note.querySelector(".cm-status").textContent = "";
    note.querySelector(".cm-kind").textContent = item.source;
    note.querySelector(".cm-title").textContent = item.subject;
    note.querySelector(".cm-text").textContent = item.text;
    stamp(note.querySelector("time"), item);
    link.textContent = "Open in " + apps[item.app] + " →";
    link.href = item.url;
    record.open = false;
    const fields = record.querySelectorAll("dd");
    fields[0].textContent = apps[item.app];
    fields[1].textContent = item.record;
    inbox.hidden = true;
    note.hidden = false;
    body.scrollTop = 0;
    back.focus({preventScroll: true});
  }
  function showList(focus) {
    active = null;
    note.hidden = true;
    link.removeAttribute("href");
    inbox.hidden = false;
    body.scrollTop = position;
    if (focus) {
      const target = origin || list.querySelector(".cm-pick") ||
        (drawer.open ? drawer.querySelector(".cm-toggle") : rail.querySelector("summary"));
      target.focus({preventScroll: true});
      // If new deliveries moved this row, reveal it within the list only.
      if (list.contains(target)) {
        const row = target.getBoundingClientRect(), view = body.getBoundingClientRect();
        if (row.top < view.top) body.scrollTop -= view.top - row.top;
        else if (row.bottom > view.bottom) body.scrollTop += row.bottom - view.bottom;
      }
    }
  }
  function row(item) {
    const li = document.createElement("li");
    const pick = document.createElement("button");
    pick.type = "button";
    pick.className = "cm-pick";
    pick.dataset.app = item.app;
    const meta = document.createElement("span");
    meta.className = "cm-meta";
    const label = document.createElement("span");
    label.className = "cm-kind";
    label.textContent = item.source;
    const clock = document.createElement("time");
    stamp(clock, item);
    meta.append(label, clock);
    pick.textContent = item.subject;
    pick.prepend(meta);
    pick.addEventListener("click", () => show(item, pick));
    li.append(pick);
    return li;
  }

  let previous = [];
  async function refresh() {
    // On a phone, wait until the reader actually opens Club mail.
    // Without dialog support the ordinary details pane remains usable.
    if (drawer.contains(body) && !drawer.open) return;
    pending?.abort();
    const request = new AbortController();
    pending = request;
    const timer = setTimeout(() => request.abort(), 4500);
    if (!previous.length) status.textContent = "Opening inbox…";
    if (start) start.hidden = true;
    const account = await selectInbox(request.signal);
    if (pending !== request || (account !== "member" && account !== "admin")) {
      clearTimeout(timer);
      if (pending === request) {
        pending = null;
        reset();
      }
      return;
    }
    if (start) {
      heading.textContent = account === "admin" ? "Administrator inbox" : "Member inbox";
    }
    const sources = Object.keys(apps);
    const replies = await Promise.allSettled(sources.map(app => read(app, account, request.signal)));
    clearTimeout(timer);
    if (pending !== request) return;
    pending = null;
    const messages = [], missing = [];
    replies.forEach((reply, i) => {
      if (reply.status === "fulfilled") messages.push(...reply.value);
      else missing.push(apps[sources[i]]);
    });
    messages.sort((a, b) => b.at - a.at);
    const keys = messages.map(item => item.key);
    // A temporarily missing source says nothing about an open message.
    const offline = active && missing.includes(apps[note.dataset.app]);
    const lost = active && !offline && !keys.includes(active);
    note.querySelector(".cm-status").textContent = offline ? "Updates from " + apps[note.dataset.app] + " are unavailable." : "";
    if (keys.length !== previous.length || keys.some((key, i) => key !== previous[i])) {
      const focused = list.contains(document.activeElement);
      const current = active || previous[Array.from(list.children).indexOf(document.activeElement?.parentElement)];
      const before = body.scrollTop;
      list.replaceChildren(...messages.map(row));
      previous = keys;
      origin = list.children[keys.indexOf(current)]?.firstElementChild;
      if (focused) (origin || list.querySelector(".cm-pick") || status).focus({preventScroll: true});
      if (!active) body.scrollTop = before;
    }
    if (lost) showList(note.contains(document.activeElement));
    count.textContent = String(messages.length);
    count.hidden = missing.length === sources.length;
    if (!missing.length && document.activeElement === retry) {
      (list.querySelector(".cm-pick") || status).focus({preventScroll: true});
    }
    retry.hidden = !missing.length;
    let text = "";
    if (missing.length) text = "Mail from " + missing.join(", ") + " is unavailable.";
    else if (lost) text = "This message is no longer available.";
    else if (!messages.length) text = "No club updates yet.";
    status.textContent = text;
  }

  back.addEventListener("click", () => showList(true));
  retry.addEventListener("click", refresh);
  // The same reading pane moves into a native modal on small screens.
  // The browser owns focus trapping, return to the opener and inert content.
  function layout() {
    if (!launch || typeof drawer.showModal !== "function") return;
    const focus = document.activeElement;
    const reading = body.contains(focus);
    if (wide.matches) {
      if (drawer.open) {
        drawer.close();
        rail.open = true;
      }
      rail.append(body);
      rail.removeAttribute("data-drawer");
      launch.hidden = true;
      if (reading) focus.focus({preventScroll: true});
      else if (focus === launch || drawer.contains(focus)) rail.querySelector("summary").focus({preventScroll: true});
    } else {
      drawer.append(body);
      launch.hidden = false;
      rail.dataset.drawer = "";
      if (reading || rail.contains(focus)) launch.focus({preventScroll: true});
    }
  }
  layout();
  wide.addEventListener("change", () => {
    layout();
    if (wide.matches) refresh();
  });
  launch?.addEventListener("click", () => {
    drawer.showModal();
    refresh();
  });
  drawer.querySelector("button").addEventListener("click", () => drawer.close());
  drawer.addEventListener("cancel", e => {
    if (active) {
      e.preventDefault();
      showList(true);
    }
  });
  rail.addEventListener("keydown", e => {
    if (e.key === "Escape" && active && rail.open) {
      e.preventDefault();
      showList(true);
    }
  });
  const header = document.querySelector(".masthead");
  if (header && window.ResizeObserver) {
    new ResizeObserver(() => {
      rail.style.setProperty("--cm-top", Math.ceil(header.getBoundingClientRect().height) + "px");
    }).observe(header);
  }
  document.addEventListener("htmx:afterRequest", e => {
    if (e.detail.successful && e.detail.requestConfig?.verb === "post") refresh();
  });
  function reset() {
    previous = [];
    list.replaceChildren();
    showList(false);
    status.textContent = "";
    count.hidden = retry.hidden = true;
    if (start) {
      heading.textContent = "Inbox";
      start.hidden = false;
    }
  }
  window.addEventListener("pagehide", () => {
    pending?.abort();
    pending = null;
    reset();
  });
  window.addEventListener("pageshow", event => {
    if (event.persisted) refresh();
  });
  refresh();
})();
