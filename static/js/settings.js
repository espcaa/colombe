document.querySelector(".settings-button").addEventListener("click", () => {
  document.querySelector("#settings").showModal();
});

document.querySelector(".settings-fields").addEventListener("input", (e) => {
  const { theme, hue } = e.currentTarget.elements;

  const html = document.documentElement;
  html.dataset.theme = theme.value;
  html.style.setProperty("--hue-primary", hue.value);
});
