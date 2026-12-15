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
