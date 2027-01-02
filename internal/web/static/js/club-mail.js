// Club mail is public demo activity. Fetch without the visitor's credentials.
// Guests use the ordinary link to open the app. Never probe a protected page.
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
    if (app === "register" && kind === "reserved" && item.account === "club") {
      // A public calendar key, never a private cancellation ID or a supplied URL.
      const slot = /^(SBSC-DGY-0(?:0[1-6]|1[1-4]))\/(\d{4}-\d{2}-\d{2})\/(Morning|Afternoon)$/.exec(record);
      if (!slot) return;
      return "https://register.demo.backbar.run/reservations?dinghy=" + slot[1] + "&day=" + slot[2] + "&session=" + slot[3];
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
    const sailing = app === "register" && item?.kind === "reserved";
    if (!url || (sailing ? item.account !== "club" : !["member", "admin"].includes(item.account)) ||
        typeof item.subject !== "string" || !item.subject.trim() || item.subject.length > 200 ||
        typeof item.body !== "string" || !item.body.trim() || item.body.length > 600 ||
        typeof item.sample !== "boolean" || item.at <= 0 || item.at > 8640000000000000) throw new Error("Invalid club notice");
    return {
      key: [app, item.record, item.kind, item.comment || "", item.at].join("/"),
      app, url, subject: item.subject, text: item.body, account: item.account,
      source: apps[app] + (item.sample ? " · Example" : ""),
      at: item.at, record: item.record, sailing, sample: item.sample
    };
  }

  async function read(app, account, signal) {
    const response = await fetch("/club-mail/" + app, {
      credentials: "omit", redirect: "error", mode: "same-origin", cache: "no-store",
      headers: app === "register" ? {"X-Club-Sessions": "1"} : {},
      referrerPolicy: "no-referrer", signal
    });
    if (response.status !== 200 || !/^application\/json(?:;|$)/i.test(response.headers.get("content-type") || "")) {
      throw new Error("No club mail");
    }
    const items = await response.json();
    // Register can include the public calendar (ten boats, eight sessions)
    // alongside the same twenty activity messages. Older servers omit it.
    if (!Array.isArray(items) || items.length > (app === "register" ? 100 : 20)) throw new Error("Invalid mail list");
    const messages = items.map(item => message(app, item));
    const slots = messages.filter(item => item.sailing).length;
    if (slots > 80 || messages.length - slots > 20) throw new Error("Invalid mail list");
    return messages.filter(item => item.sailing || item.account === account);
  }

  let active, origin, position = 0, pending;
  function stamp(el, item) {
    el.dateTime = new Date(item.at).toISOString();
    el.textContent = (item.sailing ? "Sails " : "") + date.format(item.at);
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
  function focusRow(target) {
    target.focus({preventScroll: true});
    // A delivery may have moved the row. Only scroll the mail list.
    if (list.contains(target)) {
      const row = target.getBoundingClientRect(), view = body.getBoundingClientRect();
      if (row.top < view.top) body.scrollTop -= view.top - row.top;
      else if (row.bottom > view.bottom) body.scrollTop += row.bottom - view.bottom;
    }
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
      focusRow(target);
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

  // Register orders the opted-in public calendar by newest reservation.
  // Keep that order when passing the current slots to the rest of the page.
  function calendar(messages) {
    const sessions = messages.filter(item => item.sailing);
    const order = sessions.map(item => item.record);

    // Only a validated Register response can update a picker or count.
    document.dispatchEvent(new CustomEvent("club:sessions", {detail: sessions.map(item => item.url)}));
    showReservationCount(order.length);
    return order;
  }

  function showReservationCount(total) {
    if (!launch) return;
    if (total) {
      launch.dataset.sessions = String(total);
      launch.setAttribute("aria-description", total === 1 ?
        "1 upcoming club reservation" : total + " upcoming club reservations");
    } else {
      delete launch.dataset.sessions;
      launch.removeAttribute("aria-description");
    }
  }

  let previous = [];
  async function refresh() {
    const account = body.dataset.account;
    if (account !== "member" && account !== "admin") return;
    // While the phone drawer is closed only the public calendar is
    // needed. Leave the other two feeds until the visitor opens mail.
    const calendarOnly = drawer.contains(body) && !drawer.open;
    pending?.abort();
    const request = new AbortController();
    pending = request;
    const timer = setTimeout(() => request.abort(), 4500);
    if (!calendarOnly && !previous.length) status.textContent = "Opening inbox…";
    const sources = calendarOnly ? ["register"] : Object.keys(apps);
    let order;
    const replies = await Promise.allSettled(sources.map(async app => {
      const items = await read(app, account, request.signal);
      if (request.signal.aborted) throw new Error("Club mail request expired");
      if (app === "register" && pending === request) order = calendar(items);
      return items;
    }));
    clearTimeout(timer);
    if (pending !== request) return;
    pending = null;
    if (!order) {
      // An unavailable calendar is different from a successful empty one.
      document.dispatchEvent(new CustomEvent("club:sessions-unavailable"));
      showReservationCount(0);
      order = [];
    }
    if (calendarOnly) return;
    const messages = [], missing = [];
    replies.forEach((reply, i) => {
      if (reply.status === "fulfilled") messages.push(...reply.value);
      else missing.push(apps[sources[i]]);
    });
    // Lead with the receipt or the newest booking. Keep actual
    // account activity visible even when the club has a full calendar.
    const selected = document.querySelector("#reservation-receipt[data-reserved]")?.dataset.reserved;
    const first = order.includes(selected) ? selected : order[0];
    function rank(item) {
      if (item.sailing) return item.record === first ? 0 : 2;
      return item.sample ? 3 : 1;
    }
    messages.sort((a, b) => rank(a) - rank(b) ||
      (a.sailing ? order.indexOf(a.record) - order.indexOf(b.record) : b.at - a.at));
    const keys = messages.map(item => item.key);
    // A temporarily missing source says nothing about an open message.
    const offline = active && missing.includes(apps[note.dataset.app]);
    const lost = active && !offline && !keys.includes(active);
    note.querySelector(".cm-status").textContent = offline ? "Updates from " + apps[note.dataset.app] + " are unavailable." : "";
    count.textContent = String(messages.length);
    count.hidden = missing.length > 0;
    const retryFocused = !missing.length && document.activeElement === retry;
    retry.hidden = !missing.length;
    let text = "";
    if (missing.length) text = "Mail from " + missing.join(", ") + " is unavailable.";
    else if (lost) text = "This message is no longer available.";
    else if (!messages.length) text = "No club updates yet.";
    status.textContent = text;
    if (keys.length !== previous.length || keys.some((key, i) => key !== previous[i])) {
      const focused = list.contains(document.activeElement);
      const index = active ? previous.indexOf(active) :
        Array.from(list.children).indexOf(document.activeElement?.parentElement);
      const match = keys.indexOf(active || previous[index]);
      const before = body.scrollTop;
      list.replaceChildren(...messages.map(row));
      previous = keys;
      // A cancelled reservation can disappear while this tab is away.
      // Stay at the same place in the list if the message is gone.
      const next = match >= 0 ? match : Math.min(index, keys.length - 1);
      origin = list.children[next]?.firstElementChild;
      if (!active) body.scrollTop = before;
      if (focused) focusRow(origin || list.querySelector(".cm-pick") || status);
    }
    if (lost) showList(note.contains(document.activeElement));
    if (retryFocused) focusRow(list.querySelector(".cm-pick") || status);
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
    showReservationCount(0);
  }
  // A booking or repair can change in another tab. Read once on return,
  // even when the browser sends both visibilitychange and pageshow.
  let visible = false;
  function visibility() {
    if (document.hidden) {
      visible = false;
    } else if (!visible) {
      visible = true;
      refresh();
    }
  }
  window.addEventListener("pagehide", () => {
    visible = false;
    pending?.abort();
    pending = null;
    reset();
  });
  window.addEventListener("pageshow", visibility);
  document.addEventListener("visibilitychange", visibility);
  visibility();
})();
