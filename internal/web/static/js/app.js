document.addEventListener("alpine:init", () => {
  Alpine.data("requestSend", () => ({
    pending: false,
    uncertain: false,
    get locked() { return this.pending || this.uncertain; },
    get hideCheck() { return !this.locked; },
    get hideResume() { return !this.uncertain; },
    rememberAttempt() {
      // Keep only the retry key and whether the send needs checking,
      // on this form's history entry. Never store the member's words.
      const key = this.$root.elements.namedItem("attempt")?.value;
      if (!key) return;
      try {
        history.replaceState({ ...history.state, requestAttempt: { key, check: this.locked } }, "");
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
