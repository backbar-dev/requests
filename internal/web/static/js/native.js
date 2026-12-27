// Check formats on blur. The server still validates every submission.
(() => {
  "use strict";
  const message = (el) => {
    const ids = (el.getAttribute("aria-describedby") || "").split(/\s+/);
    for (const id of ids) {
      const m = id && document.getElementById(id);
      if (m && m.classList.contains("field-error")) return m;
    }
    return null;
  };
  const check = (el) => {
    // An empty field is a question for the server when the form is sent,
    // not a format to judge on the way past.
    if (el.value === "") {
      el.removeAttribute("aria-invalid");
      const m = message(el);
      if (m) m.hidden = true;
      return;
    }
    const ok = el.checkValidity();
    const m = message(el);
    if (ok) el.removeAttribute("aria-invalid");
    else el.setAttribute("aria-invalid", "true");
    if (m) m.hidden = ok;
  };
  document.addEventListener("focusout", (e) => {
    if (e.target.matches && e.target.matches("[data-check]")) check(e.target);
  });
  document.addEventListener("input", (e) => {
    const el = e.target;
    if (el.matches && el.matches("[data-check][aria-invalid]")) check(el);
  });
})();

// Keep native keyboard and assistive activation on the conversation link.
// Pointer navigation targets its list item so the browser will not draw a
// keyboard ring around a whole card. Tab still reaches the link first.
document.querySelector("[data-return-row]")?.addEventListener("click", event => {
  if (!event.isTrusted || !event.detail || event.button || event.defaultPrevented ||
      event.ctrlKey || event.shiftKey || event.altKey || event.metaKey) return;
  const url = new URL(event.currentTarget.href);
  if (url.origin !== location.origin || url.pathname !== "/requests" || !url.hash.startsWith("#request-")) return;
  url.hash = url.hash.replace(/^#request-/, "#row-");
  event.preventDefault();
  location.assign(url);
});
