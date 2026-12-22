"use strict";
function parseWiFi(raw) {
  if (!raw.startsWith("WIFI:")) throw Error();
  const fields = new Map();
  let item = "", escaped = false;
  for (const c of raw.slice(5)) {
    if (escaped) { item += c; escaped = false; }
    else if (c === "\\") escaped = true;
    else if (c === ";") {
      const colon = item.indexOf(":");
      if (colon > 0) fields.set(item.slice(0, colon), item.slice(colon + 1));
      item = "";
    } else item += c;
  }
  const name = fields.get("S"), key = fields.get("P");
  if (!/^WPA2?$/i.test(fields.get("T") || "WPA") || !name || !key || key.length < 8 ||
      new TextEncoder().encode(name).length > 32 || new TextEncoder().encode(key).length > 63 ||
      /[\r\n\0]/.test(name + key)) throw Error();
  return {name, key};
}

const byID = id => document.getElementById(id);
const password = byID("password"), toggle = byID("toggle");
const network = byID("network"), ssid = byID("ssid"), manual = byID("manual");
const imageInput = byID("image"), statusLine = byID("feedback");
const initialHint = statusLine.textContent;

// Without JavaScript either the native selector or the text field can be
// used. With it, only show and submit the field the user is working with.
function showEntryMode() {
  if (!network) return;
  const other = network.value === "manual";
  manual.hidden = !other;
  ssid.disabled = !other;
  ssid.required = other;
  network.required = true;
}
if (network) {
  showEntryMode();
  network.addEventListener("change", () => {
    showEntryMode();
    password.value = "";
    statusLine.textContent = initialHint;
    if (!manual.hidden) ssid.focus();
  });
}
toggle.hidden = false;
toggle.addEventListener("click", () => {
  password.type = password.type === "password" ? "text" : "password";
  toggle.textContent = password.type === "password" ? "Show" : "Hide";
});
if (window.jsQR) byID("import").hidden = false;
function fillWiFi({name, key}) {
  password.type = "password";
  toggle.textContent = "Show";
  if (network) {
    const match = Array.from(network.options).find(o =>
      !o.disabled && o.value !== "manual" && o.textContent === name);
    network.value = match ? match.value : "manual";
    showEntryMode();
  }
  ssid.value = ssid.disabled ? "" : name;
  password.value = key;
  statusLine.textContent = "Details filled in. Check the Wi-Fi name before connecting.";
}
imageInput.addEventListener("change", async () => {
  const file = imageInput.files[0];
  if (!file) return;
  imageInput.disabled = true;
  statusLine.textContent = "Reading the QR code…";
  const url = URL.createObjectURL(file);
  try {
    if (file.size > 18 * 1024 * 1024) throw Error();
    const image = new Image();
    image.src = url;
    await image.decode();
    const scale = Math.min(1, 1600 / Math.max(image.width, image.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(image.width * scale);
    canvas.height = Math.round(image.height * scale);
    const ctx = canvas.getContext("2d");
    ctx.drawImage(image, 0, 0, canvas.width, canvas.height);
    const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height);
    const code = jsQR(pixels.data, pixels.width, pixels.height);
    fillWiFi(parseWiFi(code.data));
  } catch {
    statusLine.textContent = "Couldn’t read a WPA2 Wi-Fi code. Crop the image or enter the details above.";
  } finally {
    URL.revokeObjectURL(url);
    imageInput.value = "";
    imageInput.disabled = false;
  }
});
