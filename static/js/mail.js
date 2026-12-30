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

// a reply if the button has data about an email, a new email otherwise
async function startComposer(button) {
  const composer = document
    .querySelector("#composer")
    .content.firstElementChild.cloneNode(true);
  for (const name in button.dataset)
    composer.elements[name].value = button.dataset[name];

  if (button.matches(".new-email")) {
    closeMessage();
    document.querySelector("#reader").replaceChildren(composer);
  } else {
    // on top of the email it replies to
    const card =
      button.closest(".thread-card") ??
      document.querySelector("#reader .opened");
    card.before(composer);
  }
  htmx.process(composer);
  composer.scrollIntoView({ block: "nearest" });
  await Promise.all([
    import("./vendor/purify.min.js"),
    import("./vendor/squire.js"),
  ]);

  editor = new Squire(composer.querySelector(".composer-body"));
  editor.addEventListener("pathChange", () => {
    for (const button of composer.querySelectorAll("[data-format]")) {
      const [tag] = formats[button.dataset.format];
      button.setAttribute("aria-pressed", editor.hasFormat(tag));
    }
  });
  composer.elements.to.value ? editor.focus() : composer.elements.to.focus();
}

// false if the user wants to keep writing, or if it's being sent
function closeComposer() {
  if (document.querySelector(".composer-send.htmx-request")) return false;
  if (composerText() && !confirm("Discard this email?")) return false;

  editor?.destroy();
  editor = null;
  document.querySelector("#reader .composer")?.remove();
  if (!document.querySelector("#reader").children.length) closeMessage();
  return true;
}

document.addEventListener("click", (e) => {
  const start = e.target.closest(".reply-button, .new-email");
  if (start && closeComposer()) startComposer(start);
  if (e.target.closest(".composer-discard")) closeComposer();

  const button = e.target.closest("[data-format]");
  if (button) {
    const [tag, add, remove] = formats[button.dataset.format];
    editor.hasFormat(tag) ? remove() : add();
  }
});

document.addEventListener("htmx:configRequest", (e) => {
  e.detail.headers.Timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (!e.detail.elt.matches(".composer-send")) return;

  e.detail.parameters.html = editor.getHTML();
  e.detail.parameters.text = document.querySelector(
    "#reader .composer-body",
  ).innerText;
});

document.addEventListener("htmx:afterRequest", (e) => {
  if (!e.detail.elt.matches(".composer-send") || !e.detail.successful) return;

  editor.setHTML("");
  closeComposer();
  document.querySelector("#reader").scrollTop = 0; // show the new card
});

document.addEventListener("htmx:sendError", (e) => {
  if (!e.detail.elt.matches(".composer-send")) return;

  document.querySelector("#reader .composer-error").innerHTML =
    '<div class="alert alert--danger">Connection lost, check your Sent folder before trying again</div>';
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
  document
    .querySelector(".message-row[aria-current]")
    ?.removeAttribute("aria-current");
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
  if (e.detail.xhr.status >= 400) {
    e.detail.shouldSwap = true;
    e.detail.selectOverride = "unset"; // errors don't have what hx-select looks for
  }
  // an email that was still loading when the user started writing
  if (
    e.detail.target.id === "reader" &&
    document.querySelector("#reader .composer")
  )
    e.detail.shouldSwap = false;
});

// mobile back button
document.addEventListener("click", (e) => {
  if (!e.target.closest(".message-view-mobile-back")) return;
  if (!closeComposer()) return;

  closeMessage();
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

new EventSource("/mail/events").addEventListener("message", () => {
  htmx.trigger("body", "new-mail");
});
