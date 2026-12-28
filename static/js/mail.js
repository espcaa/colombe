let editor;

// tag it makes, how to add it, how to remove it
const formats = {
  bold: ["B", () => editor.bold(), () => editor.removeBold()],
  italic: ["I", () => editor.italic(), () => editor.removeItalic()],
  link: ["A", addLink, () => editor.removeLink()],
  list: ["UL", () => editor.makeUnorderedList(), () => editor.removeList()],
  quote: [
    "BLOCKQUOTE",
    () => editor.increaseQuoteLevel(),
    () => editor.decreaseQuoteLevel(),
  ],
};

function addLink() {
  const url = prompt("Link to", "https://");
  if (url) editor.makeLink(url);
}

function composerText() {
  return document.querySelector("#reader .composer-body")?.textContent.trim();
}

async function startReply({ to, subject }) {
  const composer = document
    .querySelector("#composer")
    .content.firstElementChild.cloneNode(true);
  composer.elements.to.value = to;
  composer.elements.subject.value = subject;
  document.querySelector("#reader .message-view-header").after(composer); // always on top of the thread
  composer.scrollIntoView({ block: "nearest" });
  await Promise.all([
    import("/static/js/vendor/purify.min.js"),
    import("/static/js/vendor/squire.js"),
  ]);

  editor = new Squire(composer.querySelector(".composer-body"));
  editor.addEventListener("pathChange", () => {
    for (const button of composer.querySelectorAll("[data-format]")) {
      const [tag] = formats[button.dataset.format];
      button.setAttribute("aria-pressed", editor.hasFormat(tag));
    }
  });
  editor.focus();
}

// false if the user wants to keep writing
function closeComposer() {
  if (composerText() && !confirm("Discard this email?")) return false;

  editor?.destroy();
  editor = null;
  document.querySelector("#reader .composer")?.remove();
  return true;
}

document.addEventListener("click", (e) => {
  const reply = e.target.closest(".reply-button");
  if (reply && closeComposer()) startReply(reply.dataset);
  if (e.target.closest(".composer-discard")) closeComposer();

  const button = e.target.closest("[data-format]");
  if (button) {
    const [tag, add, remove] = formats[button.dataset.format];
    editor.hasFormat(tag) ? remove() : add();
  }
});

// keep the text selected when clicking on a format button
document.addEventListener("mousedown", (e) => {
  if (e.target.closest("[data-format]")) e.preventDefault();
});

addEventListener("beforeunload", (e) => {
  if (composerText()) e.preventDefault();
});

function closeMessage() {
  document.querySelector("#reader").innerHTML =
    '<p class="mail-reader-empty">Select a message to read</p>';
}

document.addEventListener("htmx:beforeRequest", (e) => {
  const row = e.detail.elt.closest(".message-row, .folder");
  if (!row) return; // not a message or folder select thing
  if (!closeComposer()) return e.preventDefault();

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
  if (!closeComposer()) return;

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
