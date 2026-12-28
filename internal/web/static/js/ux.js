(() => {
  "use strict";
  const reduced = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const main = document.querySelector("main");
  const masthead = document.querySelector(".masthead");

  // Circuit returns to the inbox. Follow only a link the new account
  // actually received there. Never carry a draft or a URL across roles.
  const visitor = main?.querySelector(".actor-label[data-visit]");
  const switcher = visitor?.querySelector("a.demo-switch");
  if (switcher && window.navigation) {
    const key = "requests.switch";
    const returnWindow = 5 * 60 * 1000; // Allow time to enter the administrator code.
    const { visit, account } = visitor.dataset;
    try {
      const marker = sessionStorage.getItem(key);
      sessionStorage.removeItem(key);
      if (marker && location.pathname === "/requests" && !location.search && !location.hash) {
        const saved = JSON.parse(marker);
        const age = Date.now() - saved.at;
        const row = document.getElementById("request-" + saved.id);
        if (age >= 0 && age < returnWindow && saved.visit === visit && saved.account !== account &&
            row?.matches("a.queue-row-link") && row.origin === location.origin &&
            row.pathname === "/requests/" + saved.id) {
          location.replace(row.href);
        }
      }
    } catch { /* Storage is optional. The inbox still works. */ }

    const thread = location.pathname.match(/^\/requests\/([0-9A-HJKMNP-TV-Z]{26})$/);
    if (thread && document.getElementById("thread-summary")) {
      // WebKit may report userInitiated=false for a real switch. Verify
      // the gesture on the link, then consume it on the next navigation.
      let activation, undo;
      switcher.addEventListener("click", event => {
        activation = event.isTrusted && event.button === 0 &&
          !event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey ? event : null;
      });
      window.navigation.addEventListener("navigate", event => {
        const click = activation;
        activation = null;
        // A stopped switch or a 204 can leave us here without an abort
        // in WebKit. A later navigation must not inherit that switch.
        undo?.();
        undo = null;
        if (!click || click.defaultPrevented || event.sourceElement !== switcher || event.destination.url !== switcher.href) return;
        if (event.defaultPrevented || event.signal.aborted) return;
        // On a redirect-only switch WebKit can read the inbox before
        // pagehide. Save now and undo only this attempt if we stay here.
        const marker = JSON.stringify({ visit, account, id: thread[1], at: Date.now() });
        try {
          sessionStorage.setItem(key, marker);
          undo = () => {
            try {
              if (sessionStorage.getItem(key) === marker) sessionStorage.removeItem(key);
            } catch { /* Storage is optional. */ }
          };
          event.signal.addEventListener("abort", undo, { once: true });
        } catch { /* The ordinary switch still works. */ }
      });
    }
  }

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
  // Keep a long queue's shortcut out of the way of the phone's Account button.
  const queue = document.querySelector(".cr #queue-results");
  (queue && masthead ? masthead : document.body).appendChild(top);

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

  // A member can switch apps while a request or clubroom enquiry is open.
  // Compare with the supplied defaults, including after the dialog opens.
  // Never store the text. Sending one form must not discard a second draft.
  if (masthead?.querySelector("[data-club-menu]")) {
    const forms = "#hire, #request-form";
    const warn = event => event.preventDefault();
    function changed(field) {
      if (field.type === "radio" || field.type === "checkbox") return field.checked !== field.defaultChecked;
      if (field.tagName === "SELECT") {
        const initial = Array.from(field.options).find(option => option.defaultSelected) || field.options[0];
        return field.selectedOptions[0] !== initial;
      }
      return field.value !== field.defaultValue;
    }
    function protect(submitting) {
      const draft = Array.from(document.querySelectorAll(forms)).some(form =>
        form !== submitting && (form.hasAttribute("data-unsent") ||
          Array.from(form.querySelectorAll("input:not([type=hidden]), select, textarea")).some(changed)));
      if (draft) window.addEventListener("beforeunload", warn);
      else window.removeEventListener("beforeunload", warn);
    }
    document.addEventListener("input", event => {
      if (event.target.form?.matches(forms)) protect();
    });
    window.addEventListener("submit", event => {
      if (!event.defaultPrevented && event.target.matches(forms)) protect(event.target);
    });
    window.addEventListener("pageshow", () => protect());
    protect();
  }

  // On a lost response, keep the submitted key on this history entry so
  // that a reload can retry the same write. The words stay in the form.
  // Reading the thread cannot match a particular send. Retrying this
  // form can, even if two members happen to type the same words.
  function unconfirmedReply(form) {
    if (form.elements.namedItem("draft")?.value === "separate") {
      return "Your edits are still here. Choose Start a separate draft again to continue.";
    }
    if (!form.elements.namedItem("attempt")?.value || !form.elements.namedItem("body")?.value.trim()) {
      return "We couldn’t confirm the save. Check the conversation before sending another comment.";
    }
    return "We couldn’t confirm the save. Choose Add comment again with the same text. It will only appear once.";
  }
  function visitEnded(xhr) {
    return xhr.status === 409 && xhr.getResponseHeader("HX-Redirect") === "/requests?visit=ended";
  }
  function rememberReply(form, check = true) {
    const key = form.elements.namedItem("attempt")?.value;
    if (!key) return;
    try {
      const generation = form.elements.namedItem("demo_generation")?.value;
      history.replaceState({ ...history.state, replyAttempt: { key, check, generation } }, "");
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
      if (event.target.id !== "comment") return;
      protectReply();
      // Keep the field in place as the next comment begins.
      const receipt = document.getElementById("reply-receipt");
      if (receipt && !receipt.hidden) {
        receipt.hidden = true;
        event.target.setAttribute("aria-describedby", "reply-feedback");
      }
    });
    document.addEventListener("htmx:afterSwap", protectReply);
    // A reset is a definite refusal. Disarm the draft warning before htmx
    // follows the redirect, or choosing Stay strands a disabled form.
    document.addEventListener("htmx:beforeOnLoad", (event) => {
      const { elt, xhr } = event.detail;
      if (!elt.matches("form.reply-form") || !visitEnded(xhr)) return;
      elt.elements.namedItem("body").value = "";
      window.removeEventListener("beforeunload", warn);
      forgetReply();
    });
    window.addEventListener("pageshow", () => {
      protectReply();
      const saved = history.state?.replyAttempt;
      const field = document.querySelector("form.reply-form input[name=attempt]");
      if (!field || typeof saved?.key !== "string" || !saved.key) return;
      // A reload after a lost response can reopen the same request number
      // in a different dataset. Do not attach an old retry to the new form.
      const generation = field.form.elements.namedItem("demo_generation")?.value;
      if (generation && generation !== saved.generation) {
        window.removeEventListener("beforeunload", warn);
        window.location.replace("/requests?visit=ended");
        return;
      }
      field.value = saved.key;
      if (saved.check) document.getElementById("reply-feedback").textContent = unconfirmedReply(field.form);
    });
    // Disabling a keyboard user's submit button can drop focus onto the
    // document. Leave any deliberate move during the request alone.
    document.addEventListener("htmx:beforeRequest", (event) => {
      const { elt, xhr } = event.detail;
      if (!elt.matches("form.reply-form") || !elt.querySelector("button:focus-visible")) return;
      xhr.addEventListener("loadend", () => {
        if (document.activeElement === document.body) {
          document.querySelector("#conversation #comment")?.focus({ preventScroll: true });
        }
      }, { once: true });
    });
    document.addEventListener("htmx:beforeSend", (event) => {
      const form = event.detail.elt;
      if (!form.matches("form.reply-form")) return;
      rememberReply(form);
      const receipt = form.querySelector("#reply-receipt");
      if (receipt) {
        receipt.remove();
        form.querySelector("#comment").setAttribute("aria-describedby", "reply-feedback");
      }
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

  // Keep the ordinary link until htmx is listening. After an uncertain
  // save, the author can check the thread before choosing to send again.
  const watch = '#conversation a[data-poll]';
  const shownThread = new WeakMap();
  function replyControl() {
    const link = document.querySelector(watch);
    if (!link || !link.hasAttribute("data-ready")) return;
    const manual = document.querySelector("#reply-check-error:not(:empty), #reply-feedback:not(:empty)");
    link.hidden = !manual && link !== document.activeElement;
    document.querySelector("[data-watching]").hidden =
      !link.hidden || !document.querySelector("#reply-check a").hidden;
  }
  document.addEventListener("htmx:afterProcessNode", (event) => {
    if (!event.detail.elt.matches(watch)) return;
    event.detail.elt.setAttribute("data-ready", "");
    replyControl();
  });
  window.addEventListener("pageshow", replyControl);
  document.addEventListener("focusout", (event) => {
    if (event.target.matches(watch)) queueMicrotask(replyControl);
  });
  function readingThread() {
    return document.hidden || !window.getSelection()?.isCollapsed ||
      document.querySelector("#thread-entries :focus, #thread-entries details[open], dialog[open]");
  }
  document.addEventListener("htmx:beforeRequest", (event) => {
    const { elt, requestConfig } = event.detail;
    if (!elt.matches(watch) || requestConfig.triggeringEvent?.type === "click") return;
    if (readingThread() || !elt.hidden) event.preventDefault();
  });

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
    const { requestConfig, serverResponse } = event.detail;
    const link = requestConfig.elt;
    if (link.matches(watch)) {
      const manual = requestConfig.triggeringEvent?.type === "click";
      if (!manual && (readingThread() || shownThread.get(link) === serverResponse)) {
        event.detail.shouldSwap = false;
        return;
      }
      shownThread.set(link, serverResponse);
    }
    const restore = holdWriter();
    // A long reply can start above the visible page. Point to the first
    // unseen comment without pulling a reader away from their draft.
    const hadReview = !!target.querySelector("#resolution-heading");
    const previous = new Set([...target.querySelectorAll("li[id^=comment-]")].map(item => item.id));
    target.addEventListener("htmx:afterSwap", () => {
      const link = document.querySelector("#reply-check a");
      const rows = [...target.querySelectorAll(":scope > ol > li[id^=comment-]")];
      const pending = rows.find(item => item.id === link.hash.slice(1));
      // A committee can mark a job resolved after the reply was read.
      // Announce the review without treating it as another comment.
      const review = requestConfig.elt.matches(watch) && target.querySelector("#resolution-heading");
      const showReview = review && (!hadReview || link.hash === "#resolution-heading");
      const next = pending || rows.find(item => !previous.has(item.id)) || (showReview && review);
      if (next) {
        link.href = "#" + next.id;
        link.textContent = next === review ? review.textContent : "Read new comment";
      } else link.removeAttribute("href");
      link.hidden = !next;
      replyControl();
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
    replyControl();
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
    if (xhr.status === 200) forgetReply();
  });

  function forgetReply() {
    const url = new URL(window.location.href);
    const state = { ...history.state };
    delete state.replyAttempt;
    url.searchParams.delete("shift");
    url.searchParams.delete("saved");
    try {
      history.replaceState(state, "", url);
    } catch { /* The fresh form already has a new key. */ }
  }

  // A missing response can follow a successful write. Leave the comment
  // in place so the author can check the conversation before retrying.
  document.addEventListener("htmx:afterRequest", (event) => {
    const { elt, xhr } = event.detail;
    if (!elt.isConnected) return;
    if (elt.matches('#conversation a[aria-controls="thread-entries"]')) {
      const restore = holdWriter();
      document.getElementById("reply-check-error").textContent = xhr.status === 200
        ? "" : "We couldn’t refresh the conversation. Choose Check for replies to try again.";
      // A retry and its new comment share one place. Moving the retry
      // link on blur could move the read link out from under a finger.
      const read = document.querySelector("#reply-check a");
      if (elt.matches(watch) && elt === document.activeElement && xhr.status === 200 && !read.hidden) {
        read.focus({ preventScroll: true });
      }
      replyControl();
      restore?.();
      return;
    }
    if (!elt.matches("form.reply-form")) return;
    if (xhr.status === 200 || xhr.status === 422 || visitEnded(xhr)) return;
    elt.querySelector("#reply-feedback").textContent = unconfirmedReply(elt);
    replyControl();
  });
})();
