document.addEventListener("alpine:init", () => {
  Alpine.data("requestDialog", () => ({
    loading: false,
    failed: false,
    changed: false,
    label: "Send a request",
    get hideError() { return !this.failed; },
    get hideLoading() { return !this.loading; },
    init() {
      if (window.htmx && this.$root.querySelector("dialog").showModal) {
        const opener = this.$root.querySelector("a");
        opener.setAttribute("aria-haspopup", "dialog");
        opener.setAttribute("aria-controls", "compose-dialog");
      }
    },
    openForm(event) {
      if (!window.htmx || !this.$refs.panel.showModal || event.defaultPrevented ||
          event.button || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
      event.preventDefault();
      this.$refs.panel.showModal();
      if (this.loading || this.$refs.fields.querySelector("form")) return;
      this.$refs.fields.closest(".compose-content").scrollTop = 0;
      this.failed = false;
      this.loading = true;
      htmx.trigger(event.currentTarget, "compose");
    },
    received(event) {
      this.loading = false;
      const form = this.$refs.fields.querySelector("#request-form");
      this.failed = !event.detail.successful || !form;
      if (this.failed) this.$refs.fields.replaceChildren();
    },
    edited() { this.changed = true; },
    closeForm() { this.$refs.panel.close(); },
    resume() {
      const { panel, opener, fields } = this.$refs;
      if (panel.open) return;
      if (this.loading) htmx.trigger(opener, "htmx:abort");
      // Keep the exact form and retry key after any edit or attempted send.
      if (this.changed) this.label = "Resume draft";
      else fields.replaceChildren();
      opener.focus({ preventScroll: true });
    },
  }));

  Alpine.data("requestSend", () => ({
    pending: false,
    uncertain: false,
    get locked() { return this.pending || this.uncertain; },
    get hideCheck() { return !this.locked; },
    get hideResume() { return !this.uncertain; },
    rememberAttempt() {
      // Keep the retry key with its dataset, never the member’s words.
      const key = this.$root.elements.namedItem("attempt")?.value;
      if (!key) return;
      try {
        const generation = this.$root.elements.namedItem("demo_generation")?.value;
        history.replaceState({ ...history.state, requestAttempt: { key, check: this.locked, generation } }, "");
      } catch {
        // A retry in the original form still works without history.
      }
    },
    send(event) {
      if (this.locked) {
        event.preventDefault();
        return;
      }
      if (event.defaultPrevented) return;
      this.pending = true;
      this.rememberAttempt();
      // Stop can follow a save. Never infer failure from an abort.
      const action = event.currentTarget.action;
      window.navigation?.addEventListener("navigate", nav => {
        if (nav.destination.url !== action) return;
        nav.signal.addEventListener("abort", () => {
          if (this.pending) {
            this.pending = false;
            this.uncertain = true;
          }
        }, { once: true });
      }, { once: true });
    },
    get notice() {
      if (this.uncertain) return "We can’t confirm whether your request was saved. Check Requests before sending again.";
      if (!this.pending) return "";
      if (!window.navigation) return "If you stopped sending, check Requests. A saved request may take time to appear.";
      return "Sending your request…";
    },
    checkQueue() {
      // Without abort signals, offer recovery after a deliberate queue check.
      if (this.pending && !window.navigation) {
        this.pending = false;
        this.uncertain = true;
      }
    },
    resume() {
      this.uncertain = false;
      this.rememberAttempt();
      this.$refs.subject.focus();
    },
    restore(event) {
      if (event.persisted) this.pending = false;
      const saved = history.state?.requestAttempt;
      const attempt = this.$root.elements.namedItem("attempt");
      if (!attempt || typeof saved?.key !== "string" || !saved.key) return;
      const generation = this.$root.elements.namedItem("demo_generation")?.value;
      if (generation && generation !== saved.generation) {
        window.location.replace("/requests?visit=ended");
        return;
      }
      attempt.value = saved.key;
      if (!saved.check) return;
      // The next entry can be the confirmation, or just another page
      // visited after Stop. Only the confirmation dismisses the reminder.
      const nav = window.navigation;
      const next = nav?.entries()[nav.currentEntry.index + 1]?.url;
      const receipt = next && new URL(next);
      if (receipt?.pathname.startsWith("/requests/") && receipt.searchParams.get("saved") === "submitted") {
        this.rememberAttempt();
      } else {
        this.uncertain = true;
      }
    },
  }));

  Alpine.data("menu", () => ({
    open: false,
    toggle() { this.open = !this.open; },
    get expanded() { return this.open ? "true" : "false"; },
    get menuClass() { return this.open ? "is-open" : ""; },
  }));
});
