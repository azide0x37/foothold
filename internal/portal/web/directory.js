"use strict";

const list = document.querySelector("#directory");
const refresh = document.querySelector(".refresh");
const feedback = document.querySelector(".feedback");
const reduce = matchMedia("(prefers-reduced-motion: reduce)");
let previous = list.innerHTML;
let busy = false;
let feedbackTimer;

function tell(message) {
  clearTimeout(feedbackTimer);
  feedback.textContent = message;
  feedbackTimer = setTimeout(() => { feedback.textContent = ""; }, 4500);
}

function enableCopy(root) {
  for (const b of root.querySelectorAll("button[data-copy]")) b.hidden = false;
}
enableCopy(document);

async function copyAddress(button) {
  const value = document.getElementById(button.dataset.copy);
  if (!value) return;
  let copied = false;
  // Most HTTP .local origins do not get the async clipboard API.
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value.textContent);
      copied = true;
    } catch {}
  }
  if (!copied) {
    const selection = window.getSelection();
    const range = document.createRange();
    range.selectNodeContents(value);
    selection.removeAllRanges();
    selection.addRange(range);
    try { copied = document.execCommand("copy"); } catch {}
    if (copied) selection.removeAllRanges();
  }
  if (!copied) {
    tell("Address selected. Use your device’s Copy command.");
    return;
  }
  const label = button.querySelector("span");
  button.classList.add("done");
  label.textContent = "Copied";
  tell("Address copied.");
  clearTimeout(button.reset);
  button.reset = setTimeout(() => {
    button.classList.remove("done");
    label.textContent = "Copy";
  }, 1800);
}

document.addEventListener("click", event => {
  const button = event.target.closest("button[data-copy]");
  if (button) copyAddress(button);
});

async function update(manual) {
  if (busy || document.hidden) return;
  busy = true;
  if (manual) refresh.setAttribute("aria-busy", "true");
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 10000);
  try {
    const response = await fetch("/services", {cache:"no-store", redirect:"error", signal:controller.signal});
    if (!response.ok) throw Error();
    const next = document.createElement("template");
    next.innerHTML = await response.text();
    const html = next.innerHTML;
    if (html !== previous) {
      if (!next.content.querySelector("ul")) throw Error();
      enableCopy(next.content);
      const replace = () => {
        const focused = list.contains(document.activeElement) && document.activeElement.id;
        list.replaceChildren(next.content);
        previous = html;
        if (focused) (document.getElementById(focused) || refresh).focus({preventScroll:true});
      };
      if (document.startViewTransition && !reduce.matches) {
        const transition = document.startViewTransition(replace);
        await transition.finished;
      } else {
        replace();
      }
      tell("Services updated.");
    } else if (manual) {
      tell("No changes to the list.");
    }
  } catch {
    tell("Couldn’t refresh. Check your connection to this Wi-Fi.");
  } finally {
    clearTimeout(timer);
    refresh.removeAttribute("aria-busy");
    busy = false;
  }
}

refresh.addEventListener("click", event => {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  update(true);
});
setInterval(() => update(false), 15000);
document.addEventListener("visibilitychange", () => update(false));
window.addEventListener("pageshow", event => { if (event.persisted) update(false); });
