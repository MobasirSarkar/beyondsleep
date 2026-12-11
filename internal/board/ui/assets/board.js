"use strict";
document.addEventListener("click", (event) => {
  const copy = event.target.closest("[data-copy]");
  if (copy) {
    navigator.clipboard.writeText(copy.dataset.copy).then(() => {
      copy.classList.add("done");
      setTimeout(() => copy.classList.remove("done"), 1400);
    });
    return;
  }
  const palette = event.target.closest("[data-palette]");
  if (palette) {
    openPalette();
    return;
  }
  const row = event.target.closest("tr[data-href]");
  if (row && !event.target.closest("a,button,input,select,label")) {
    window.location.href = row.dataset.href;
  }
  for (const open of document.querySelectorAll("details.menu[open]")) {
    if (!open.contains(event.target)) open.removeAttribute("open");
  }
});
document.addEventListener("change", (event) => {
  if (event.target.matches("[data-autosubmit]")) event.target.form.requestSubmit();
});
document.addEventListener("keydown", (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
    event.preventDefault();
    openPalette();
  }
  if (event.key === "Escape") {
    for (const open of document.querySelectorAll("details.menu[open]")) open.removeAttribute("open");
  }
});
function openPalette() {
  const dialog = document.querySelector("dialog.palette");
  if (!dialog) return;
  dialog.showModal();
  dialog.querySelector("input").focus();
}
document.addEventListener("htmx:sseMessage", (event) => {
  const region = event.detail.elt;
  if (!region || !region.classList.contains("region") || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  region.classList.remove("changed");
  void region.offsetWidth;
  region.classList.add("changed");
});
document.addEventListener("animationend", (event) => {
  if (event.animationName === "changed") event.target.classList.remove("changed");
});
function filterState(form) {
  return new URLSearchParams(new FormData(form)).toString();
}
function syncFilters() {
  for (const form of document.querySelectorAll("form.filterbar")) {
    const apply = form.querySelector("[data-filter-apply]");
    if (!apply) continue;
    form.dataset.applied ??= filterState(form);
    apply.disabled = filterState(form) === form.dataset.applied;
  }
}
document.addEventListener("input", (event) => { if (event.target.closest("form.filterbar")) syncFilters(); });
document.addEventListener("change", (event) => { if (event.target.closest("form.filterbar")) syncFilters(); });
document.addEventListener("DOMContentLoaded", syncFilters);
document.addEventListener("htmx:load", syncFilters);
function showCurrentTab() {
  const tab = document.querySelector(".tabs [aria-current]");
  if (tab) tab.parentElement.scrollLeft = tab.offsetLeft - (tab.parentElement.clientWidth - tab.offsetWidth) / 2;
}
document.addEventListener("DOMContentLoaded", showCurrentTab);
document.addEventListener("htmx:afterSettle", showCurrentTab);
