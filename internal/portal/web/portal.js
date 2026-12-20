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
toggle.hidden = false;
toggle.addEventListener("click", () => {
  password.type = password.type === "password" ? "text" : "password";
  toggle.textContent = password.type === "password" ? "Show" : "Hide";
});
if (window.jsQR) byID("import").hidden = false;
const imageInput = byID("image"), statusLine = byID("feedback");
imageInput.addEventListener("change", async () => {
  const file = imageInput.files[0];
  if (!file) return;
  imageInput.disabled = true;
  statusLine.textContent = "Reading on this phone…";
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
    const {name, key} = parseWiFi(code.data);
    password.type = "password";
    toggle.textContent = "Show";
    byID("ssid").value = name;
    password.value = key;
    statusLine.textContent = "Details filled in. Check the name before connecting.";
  } catch {
    statusLine.textContent = "Couldn’t read WPA2 Wi-Fi details. Try a closer crop or type them below.";
  } finally {
    URL.revokeObjectURL(url);
    imageInput.value = "";
    imageInput.disabled = false;
  }
});
