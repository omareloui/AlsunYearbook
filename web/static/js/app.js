// Client behavior the Vue components used to own: toasts, image loading states, the navbar
// menu, the message dialog, arrow-key navigation, the scroll-up button and the user form.
(() => {
  "use strict";

  // ---- Toasts (Notify) -------------------------------------------------------
  const FADE = 500;
  const TOAST_TITLES = { success: "Done", error: "Error", warn: "Careful", info: "Note" };
  function toast({ type = "info", message, duration } = {}) {
    const stack = document.getElementById("notifications");
    if (!stack || !message) return;
    const el = document.createElement("div");
    el.className = `notification notification--${type} notification--shown`;
    const content = document.createElement("div");
    content.className = "notification__content";
    const title = document.createElement("strong");
    title.className = "notification__title";
    title.textContent = TOAST_TITLES[type] || TOAST_TITLES.info;
    const body = document.createElement("span");
    body.className = "notification__message";
    body.textContent = message;
    content.append(title, body);
    content.style.transition = `opacity ${FADE}ms`;
    content.style.opacity = "0";
    el.append(content);
    stack.append(el);
    requestAnimationFrame(() => requestAnimationFrame(() => (content.style.opacity = "1")));
    setTimeout(() => {
      content.style.opacity = "0";
      setTimeout(() => el.remove(), FADE);
    }, duration || (type === "error" ? 5000 : 2000));
  }
  window.toast = toast;

  function readJSON(id) {
    const el = document.getElementById(id);
    if (!el) return null;
    try {
      return JSON.parse(el.textContent);
    } catch {
      return null;
    }
  }

  // ---- Images (ImageBase's skeleton, then fade in) ---------------------------
  function imageDone(img, ok) {
    const box = img.closest("[data-image]");
    if (!box || !box.classList.contains("is-loading")) return;
    box.classList.remove("is-loading");
    if (!ok) {
      box.classList.add("image-container--not-found");
    } else {
      img.classList.remove("image--hidden");
    }
    box.querySelector(".fade-overlay--hidden")?.classList.remove("fade-overlay--hidden");
    box.querySelectorAll(".text__line--hidden").forEach(l => l.classList.remove("text__line--hidden"));
    box.querySelectorAll(".text__loading-line").forEach(l => l.remove());
    box.querySelectorAll("[data-shown-class]").forEach(l => l.classList.add(l.dataset.shownClass));
    box.closest("[data-loading-root]")?.querySelectorAll(".yearbook-patch--loading")
      .forEach(p => p.classList.remove("yearbook-patch--loading"));
  }
  document.addEventListener("load", e => e.target.matches?.("[data-image] img") && imageDone(e.target, true), true);
  document.addEventListener("error", e => e.target.matches?.("[data-image] img") && imageDone(e.target, false), true);
  function checkImages(root) {
    root.querySelectorAll("[data-image].is-loading img").forEach(img => {
      if (img.complete) imageDone(img, img.naturalWidth > 0);
    });
  }

  // ---- Navbar ------------------------------------------------------------------
  function setMenu(open) {
    document.querySelector(".navbar")?.classList.toggle("is-open", open);
    document.querySelector("[data-nav-overlay]")?.classList.toggle("is-open", open);
    const burger = document.querySelector("[data-burger]");
    burger?.classList.toggle("burger-button--open", open);
    burger?.setAttribute("aria-expanded", String(open));
  }

  // ---- Dialogs -----------------------------------------------------------------
  const openDialog = () => document.querySelector("dialog[open]");

  // ---- Arrow keys (useArrowNavigation) -------------------------------------
  let navigating = false;
  document.addEventListener("keyup", e => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    if (navigating || openDialog() || e.altKey || e.ctrlKey || e.metaKey) return;
    if (e.target.closest?.("input, textarea, select, [contenteditable]")) return;
    const link = document.querySelector(e.key === "ArrowLeft" ? "[data-nav-prev]" : "[data-nav-next]");
    if (!link) return;
    navigating = true;
    setTimeout(() => (navigating = false), 500);
    location.href = link.href;
  });

  // ---- Scroll up -----------------------------------------------------------------
  function updateScrollUp() {
    document.querySelectorAll("[data-scroll-up]").forEach(b => (b.hidden = scrollY <= 500));
  }
  addEventListener("scroll", updateScrollUp, { passive: true });

  // ---- Clicks --------------------------------------------------------------------
  document.addEventListener("click", e => {
    const t = e.target;
    if (t.closest("[data-burger]")) return setMenu(!document.querySelector(".navbar")?.classList.contains("is-open"));
    if (t.closest("[data-nav-overlay]") || t.closest("[data-nav] a")) setMenu(false);
    const opener = t.closest("[data-open-dialog]");
    if (opener) {
      const d = document.getElementById(opener.dataset.openDialog);
      d?.showModal();
      d?.querySelector("textarea, input")?.focus();
      return;
    }
    if (t.closest("[data-close-dialog]")) t.closest("dialog")?.close();
    if (t.closest("[data-scroll-up]")) scrollTo({ top: 0, behavior: "smooth" });
  });

  // ---- User form (Dashboard/UserForm) --------------------------------------
  const IN_YEARBOOK = ["STUDENT", "PROFESSOR"];
  function initUserForm(root) {
    root.querySelectorAll("[data-user-form]").forEach(form => {
      const role = form.querySelector("select[name=role]");
      const blocks = form.querySelectorAll("[data-yearbook-only]");
      const sync = () => {
        const on = IN_YEARBOOK.includes(role.value);
        blocks.forEach(block => {
          block.hidden = !on;
          block.querySelectorAll("input, textarea, select").forEach(i => (i.disabled = !on));
        });
      };
      role?.addEventListener("change", sync);
      if (role && blocks.length) sync();

      const wrap = form.querySelector("[data-image-input]");
      if (!wrap) return;
      const input = wrap.querySelector("input[type=file]");
      const preview = wrap.querySelector("[data-preview]");
      const overlay = wrap.querySelector(".preview__upload-overlay");
      if (overlay) overlay.hidden = true;
      let url;
      const show = () => {
        const file = input.files[0];
        if (url) URL.revokeObjectURL(url);
        url = file ? URL.createObjectURL(file) : null;
        preview.hidden = !url;
        wrap.classList.remove("image-input--has-error");
        const box = preview.querySelector("[data-image]");
        box.classList.remove("image-container--not-found");
        let img = box.querySelector("img");
        if (!url) return img?.remove();
        if (!img) {
          img = document.createElement("img");
          img.alt = "Preview image";
          img.className = "image";
          box.append(img);
        }
        box.classList.add("is-loading");
        img.classList.add("image--hidden");
        img.src = url;
      };
      input.addEventListener("change", show);

      const drop = wrap.querySelector("[data-drop]");
      const stop = e => (e.preventDefault(), e.stopPropagation());
      ["dragenter", "dragover", "dragleave", "drop"].forEach(n => drop?.addEventListener(n, stop));
      ["dragenter", "dragover"].forEach(n => drop?.addEventListener(n, () => drop.classList.add("drop--highlighted")));
      ["dragleave", "drop"].forEach(n => drop?.addEventListener(n, () => drop.classList.remove("drop--highlighted")));
      drop?.addEventListener("drop", e => {
        if (!e.dataTransfer.files.length) return;
        input.files = e.dataTransfer.files;
        show();
      });

      form.addEventListener("htmx:beforeRequest", () => {
        if (!input.files.length) return;
        toast({ type: "info", message: "Uploading the image. That could take a while." });
        if (overlay) overlay.hidden = false;
      });
      form.addEventListener("htmx:afterRequest", () => overlay && (overlay.hidden = true));
    });
  }

  // ---- htmx ------------------------------------------------------------------------
  document.addEventListener("toast", e => toast(e.detail));
  document.addEventListener("message-sent", () => {
    const d = openDialog();
    d?.querySelector("form")?.reset();
    d?.close();
  });
  document.addEventListener("htmx:responseError", e => {
    const header = e.detail.xhr.getResponseHeader("HX-Trigger");
    try {
      const t = JSON.parse(header)?.toast;
      if (t) return toast(t);
    } catch {}
    toast({ type: "error", message: e.detail.xhr.responseText || "Something went wrong." });
  });
  document.addEventListener("htmx:sendError", () => toast({ type: "error", message: "Can't reach the server." }));
  document.addEventListener("htmx:afterSettle", e => {
    checkImages(e.target);
    initUserForm(e.target.parentElement || document);
  });

  // ---- Start -----------------------------------------------------------------------
  function start() {
    checkImages(document);
    initUserForm(document);
    updateScrollUp();
    const flash = readJSON("flash");
    if (flash) toast(flash);
    // The old Nuxt app registered a caching service worker: drop it.
    navigator.serviceWorker?.getRegistrations?.().then(rs => rs.forEach(r => r.unregister())).catch(() => {});
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
