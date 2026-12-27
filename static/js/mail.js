function closeMessage() {
  document.querySelector("#reader").innerHTML =
    '<p class="mail-reader-empty">Select a message to read</p>';
}

document.addEventListener("htmx:beforeRequest", (e) => {
  const row = e.detail.elt.closest(".message-row, .folder");
  if (!row) return; // not a message or folder select thing

  row.parentElement
    .querySelector("[aria-current]")
    ?.removeAttribute("aria-current");
  row.setAttribute("aria-current", "true");

  if (row.matches(".folder")) {
    document.querySelector(".mail-list-header h1").textContent =
      row.textContent.trim();
    closeMessage();
  }
});

document.addEventListener("htmx:beforeSwap", (e) => {
  if (e.detail.xhr.status === 500) {
    e.detail.shouldSwap = true;
    e.detail.selectOverride = "unset"; // errors don't have what hx-select looks for
  }
});

// mobile back button
document.addEventListener("click", (e) => {
  if (!e.target.closest(".message-view-mobile-back")) return;

  closeMessage();
  document
    .querySelector(".message-row[aria-current]")
    ?.removeAttribute("aria-current");
});

// make the email's iframe as tall as its content, also when a quote is opened or an image loads
document.addEventListener(
  "load",
  (e) => {
    const iframe = e.target;
    if (!iframe.matches?.(".message-view-body-html iframe")) return;

    const html = iframe.contentDocument.documentElement;
    new ResizeObserver(() => {
      iframe.style.height =
        Math.ceil(html.getBoundingClientRect().height) + "px";
    }).observe(html);
  },
  true,
);
