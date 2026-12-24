(() => {
  "use strict";
  const reduced = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const main = document.querySelector("main");
  const masthead = document.querySelector(".masthead");

  // A new row can move the restored link below the fold after HTMX swaps the queue.
  document.addEventListener("htmx:afterSettle", (event) => {
    if (event.target.id !== "queue-results") return;
    // HTMX follows the URL fragment after dispatching this event.
    requestAnimationFrame(() => {
      const link = document.activeElement;
      if (event.target.contains(link) && link.matches("a:focus-visible")) {
        link.scrollIntoView({ block: "nearest", behavior: "instant" });
      }
    });
  });

  let toast = null;
  let toastTimer = 0;
  function notify(text) {
    if (!toast) {
      toast = document.createElement("div");
      toast.className = "toast";
      toast.setAttribute("role", "status");
      toast.setAttribute("aria-live", "polite");
      document.body.appendChild(toast);
    }
    toast.textContent = text;
    toast.classList.add("is-shown");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toast.classList.remove("is-shown"), 2200);
  }

  if (main && navigator.clipboard) {
    for (const h of main.querySelectorAll("h2[id], h3[id]")) {
      if (h.closest("dialog")) continue;
      const b = document.createElement("button");
      b.type = "button";
      b.className = "copy-link";
      b.setAttribute("aria-label", "Copy a link to this section");
      b.title = "Copy a link to this section";
      b.textContent = "#";
      b.addEventListener("click", () => {
        const url = new URL(window.location.href);
        url.hash = h.id;
        navigator.clipboard.writeText(url.href).then(() => notify("Link copied"), () => {});
      });
      h.appendChild(b);
    }
  }

  const top = document.createElement("button");
  top.type = "button";
  top.className = "to-top";
  top.setAttribute("aria-label", "Back to the top of the page");
  top.textContent = "Top";
  top.addEventListener("click", () => {
    window.scrollTo({ top: 0, behavior: reduced() ? "auto" : "smooth" });
    const target = main || document.body;
    if (!target.hasAttribute("tabindex")) target.setAttribute("tabindex", "-1");
    target.focus({ preventScroll: true });
  });
  document.body.appendChild(top);

  let ticking = false;
  function onScroll() {
    ticking = false;
    const y = window.scrollY;
    top.classList.toggle("is-shown", y > window.innerHeight * 2);
    if (masthead) masthead.classList.toggle("is-compact", y > 40);
  }
  window.addEventListener("scroll", () => {
    if (!ticking) {
      ticking = true;
      window.requestAnimationFrame(onScroll);
    }
  }, { passive: true });
  onScroll();

  // Status controls can be replaced on a reply check. Keep the listener
  // on the surrounding actions and compare against the saved record, even
  // when the server has returned an invalid form for correction.
  const triage = document.getElementById("triage-form");
  if (triage) {
    const fields = Array.from(triage.querySelectorAll("[data-saved]"));
    const draft = triage.querySelector("#triage-draft");
    const save = triage.querySelector('[type="submit"]');
    const notes = document.getElementById("triage-notes");
    function checkTriage() {
      const changed = fields.some(field => field.value !== field.dataset.saved);
      draft.hidden = !changed;
      if (changed) {
        save.setAttribute("aria-describedby", "triage-reminder");
        notes.target = "_blank";
        notes.rel = "noopener";
      } else {
        save.removeAttribute("aria-describedby");
        notes.removeAttribute("target");
      }
      return changed;
    }
    triage.addEventListener("input", checkTriage);
    window.addEventListener("pageshow", checkTriage);
    draft.querySelector("button").addEventListener("click", () => {
      for (const field of fields) field.value = field.dataset.saved;
      checkTriage();
      fields[0].focus();
    });
    triage.closest(".request-actions").addEventListener("submit", (event) => {
      if (event.target === triage || !checkTriage()) return;
      event.preventDefault();
      save.focus();
    });
    checkTriage();
  }

  // On a lost response, keep the submitted key on this history entry so
  // that a reload can retry the same write. The words stay in the form.
  const unconfirmedReply =
    "We couldn’t confirm whether your comment was saved. Choose Check for replies before sending it again.";
  function rememberReply(form, check = true) {
    const key = form.elements.namedItem("attempt")?.value;
    if (!key) return;
    try {
      history.replaceState({ ...history.state, replyAttempt: { key, check } }, "");
    } catch { /* The live form still has its original key. */ }
  }
  if (document.querySelector("#conversation #comment")) {
    const warn = (event) => event.preventDefault();
    function protectReply() {
      if (document.querySelector("#conversation #comment")?.value.trim()) {
        window.addEventListener("beforeunload", warn);
      } else {
        window.removeEventListener("beforeunload", warn);
      }
    }
    document.addEventListener("input", (event) => {
      if (event.target.id === "comment") protectReply();
    });
    document.addEventListener("htmx:afterSwap", protectReply);
    window.addEventListener("pageshow", () => {
      protectReply();
      const saved = history.state?.replyAttempt;
      const field = document.querySelector("form.reply-form input[name=attempt]");
      if (!field || typeof saved?.key !== "string" || !saved.key) return;
      field.value = saved.key;
      if (saved.check) document.getElementById("reply-feedback").textContent = unconfirmedReply;
    });
    document.addEventListener("htmx:beforeSend", (event) => {
      if (event.detail.elt.matches("form.reply-form")) rememberReply(event.detail.elt);
    });
    window.addEventListener("submit", (event) => {
      // A plain form submission leaves the page to deliver this very reply.
      if (!event.defaultPrevented && event.target.matches("form.reply-form")) {
        rememberReply(event.target);
        window.removeEventListener("beforeunload", warn);
      }
    });
    protectReply();
  }

  // On return to this tab the thread and its retry message can each
  // change height. Preserve the visible writer across just those updates.
  function holdWriter() {
    const field = document.activeElement;
    if (!field?.matches('#conversation #comment, #conversation a[aria-controls="thread-entries"], #reply-check a')) return;
    const { top, bottom } = field.getBoundingClientRect();
    const viewport = window.visualViewport;
    const start = viewport?.offsetTop ?? 0;
    if (bottom <= start || top >= start + (viewport?.height ?? window.innerHeight)) return;
    return () => {
      if (field !== document.activeElement) return;
      const delta = field.getBoundingClientRect().top - top;
      if (Math.abs(delta) >= 1) window.scrollBy({top: delta, behavior: "instant"});
    };
  }

  document.addEventListener("htmx:beforeSwap", (event) => {
    const { target, shouldSwap } = event.detail;
    if (!shouldSwap || target?.id !== "thread-entries") return;
    const restore = holdWriter();
    // A long reply can start above the visible page. Point to the first
    // unseen comment without pulling a reader away from their draft.
    const previous = new Set([...target.querySelectorAll("li[id^=comment-]")].map(item => item.id));
    target.addEventListener("htmx:afterSwap", () => {
      const link = document.querySelector("#reply-check a");
      const rows = [...target.querySelectorAll(":scope > ol > li[id^=comment-]")];
      const pending = rows.find(item => item.id === link.hash.slice(1));
      const next = pending || rows.find(item => !previous.has(item.id));
      if (next) link.href = "#" + next.id;
      else link.removeAttribute("href");
      link.hidden = !next;
      restore?.();
    }, { once: true });
  });

  document.addEventListener("click", (event) => {
    const link = event.target.closest("#reply-check a[href]");
    if (!link || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    const row = document.getElementById(link.hash.slice(1));
    if (!row) return;
    event.preventDefault();
    row.focus({ preventScroll: true });
    row.scrollIntoView({ block: "start", behavior: "instant" });
    link.hidden = true;
    link.removeAttribute("href");
  });

  // A successful inline reply replaces the form but leaves the initial
  // draft and receipt parameters in the address bar. A reload would apply
  // them again. Keep the list origin, cursor and current fragment.
  document.addEventListener("htmx:afterSwap", (event) => {
    const { requestConfig, xhr } = event.detail;
    if (!requestConfig.elt.matches("form.reply-form")) return;
    if (xhr.status === 422) {
      // This send was refused. An earlier send with this key may have saved.
      rememberReply(requestConfig.elt, false);
      return;
    }
    if (xhr.status !== 200) return;
    const url = new URL(window.location.href);
    const state = { ...history.state };
    delete state.replyAttempt;
    url.searchParams.delete("shift");
    url.searchParams.delete("saved");
    try {
      history.replaceState(state, "", url);
    } catch { /* The fresh form already has a new key. */ }
  });

  // A missing response can follow a successful write. Leave the comment
  // in place so the author can check the conversation before retrying.
  document.addEventListener("htmx:afterRequest", (event) => {
    const { elt, xhr } = event.detail;
    if (!elt.isConnected) return;
    if (elt.matches('#conversation a[aria-controls="thread-entries"]')) {
      const restore = holdWriter();
      document.getElementById("reply-check-error").textContent = xhr.status === 200
        ? "" : "We couldn’t refresh the conversation. Please try again before resending a comment.";
      restore?.();
      return;
    }
    if (!elt.matches("form.reply-form")) return;
    if (xhr.status === 200 || xhr.status === 422) return;
    elt.querySelector("#reply-feedback").textContent = unconfirmedReply;
  });
})();
