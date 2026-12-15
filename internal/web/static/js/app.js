document.addEventListener("alpine:init", () => {
  Alpine.data("requestSend", () => ({
    pending: false,
    uncertain: false,
    get locked() { return this.pending || this.uncertain; },
    get hideCheck() { return !this.locked; },
    get hideResume() { return !this.uncertain; },
    send(event) {
      if (this.locked) {
        event.preventDefault();
        return;
      }
      if (event.defaultPrevented) return;
      this.pending = true;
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
      this.$refs.subject.focus();
    },
    restore(event) {
      if (event.persisted) this.pending = false;
    },
  }));

  Alpine.data("menu", () => ({
    open: false,
    toggle() { this.open = !this.open; },
    get expanded() { return this.open ? "true" : "false"; },
    get menuClass() { return this.open ? "is-open" : ""; },
  }));
});
