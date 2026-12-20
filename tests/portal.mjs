// Browser acceptance test. All credentials are synthetic and the server is loopback only.
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { spawn, execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

const tmp = mkdtempSync(join(tmpdir(), "foothold-ui-"));
const cli = resolve("dist/foothold");
const server = spawn(cli, ["preview", "--port", "0"]);
let browser, extended;
try {
  const [text] = await once(server.stdout, "data");
  const url = text.toString().match(/http:\/\/127\.0\.0\.1:\d+\//)[0];
  const key = () => randomBytes(32).toString("base64");
  const privateKey = key();
  const file = join(tmp, "test.conf");
  writeFileSync(file, ["[Interface]", "Address = 10.0.3.4/32", "PrivateKey = " + privateKey,
    "DNS = 192.168.1.1", "[Peer]", "PublicKey = " + key(), "AllowedIPs = 0.0.0.0/0, ::/0",
    "Endpoint = vpn.example.org:51820"].join("\n"));
  const out = join(tmp, "kit");
  const args = ["prepare", "--peer", file, "--country", "US", "--jellyfin", "192.168.1.8", "--out", out];
  const result = execFileSync(cli, args).toString();
  const card = readFileSync(join(out, "card.html"), "utf8");
  const setup = JSON.parse(readFileSync(join(out, "bootfs/setup.json")));
  const peer = JSON.parse(readFileSync(join(out, "bootfs/tunnel.json")));
  assert.match(setup.ID, /^[a-z]{2,4}-[a-z]{2,4}$/);
  assert.match(setup.Password, /^[a-z]{8}\.[a-z]{8}\.[a-z]{8}$/);
  const host = "foothold-" + setup.ID;
  const homeURL = "http://" + host + ".local/";
  assert(readFileSync(join(out, "bootfs/user-data"), "utf8").includes("hostname: '" + host + "'"));
  assert(card.includes(homeURL) && result.includes(homeURL));
  assert.equal(peer.PrivateKey, privateKey);
  assert(!card.includes(privateKey) && !result.includes(privateKey) && !result.includes(setup.Password));
  assert(!JSON.stringify(peer).includes("0.0.0.0/0"));
  assert.deepEqual(readFileSync(join(out, "bootfs/footholdd")),readFileSync("dist/footholdd-armv6"));
  assert.throws(() => execFileSync(cli, args, {stdio:"pipe"}));
  browser = await chromium.launch({channel:"chrome",headless:true});
  const phone = await browser.newPage({viewport:{width:390,height:844},hasTouch:true,isMobile:true});
  phone.setDefaultTimeout(5000);
  const errors = [], requests = [];
  phone.on("pageerror", e => errors.push(e));
  phone.on("request", r => requests.push(r));
  await phone.goto(pathToFileURL(join(out,"card.html")).href);
  assert.equal(await phone.locator(".password").textContent(), setup.Password);
  assert.equal(await phone.locator('a[href="http://10.77.0.1/"]').count(), 1);
  for (const width of [320, 768, 1440, 390]) {
    await phone.setViewportSize({width, height: 844});
    assert(await phone.evaluate(() => document.body.scrollWidth <= innerWidth));
    if (width === 320) {
      await phone.evaluate(() => document.documentElement.style.fontSize = "125%");
      assert(await phone.evaluate(() => document.body.scrollWidth <= innerWidth));
      await phone.evaluate(() => document.documentElement.style.fontSize = "");
    }
  }
  const image = await phone.locator("img").first().screenshot();
  const homeQR = await phone.locator(".tv img").screenshot();
  await phone.goto(url);
  await phone.screenshot({path:"dist/portal.png",fullPage:true});
  const homeLink = await phone.evaluate(async data => {
    const source = new Image();
    const url = URL.createObjectURL(new Blob([new Uint8Array(data)], {type:"image/png"}));
    source.src=url;
    await source.decode();
    const canvas=document.createElement("canvas");
    canvas.width=source.width; canvas.height=source.height;
    const ctx=canvas.getContext("2d");
    ctx.drawImage(source,0,0);
    const pixels=ctx.getImageData(0,0,canvas.width,canvas.height);
    URL.revokeObjectURL(url);
    return jsQR(pixels.data,pixels.width,pixels.height)?.data;
  }, Array.from(homeQR));
  assert.equal(homeLink, homeURL);
  assert(await phone.locator("#import").isVisible());
  assert(await phone.evaluate(() => document.body.scrollWidth <= innerWidth));
  assert.deepEqual(await phone.evaluate(() => parseWiFi("WIFI:S:Camp\\; site;T:WPA;P:good\\:one\\\\two;;")), {name:"Camp; site",key:"good:one\\two"});
  const upload = image => phone.locator("#image").setInputFiles({name:"wifi.png",mimeType:"image/png",buffer:image});
  await upload(Buffer.from("invalid sample"));
  await phone.getByText(/Couldn’t read/).waitFor();
  await upload(image);
  await phone.getByText("Details filled in.",{exact:false}).waitFor();
  assert.equal(await phone.locator("#ssid").inputValue(), "Foothold-" + setup.ID);
  assert.equal(await phone.locator("#password").inputValue(), setup.Password);
  assert(!requests.some(r=>r.method()==="POST"));
  await phone.locator("#toggle").click();
  assert.equal(await phone.locator("#password").getAttribute("type"),"text");
  await phone.locator("#toggle").click();
  await phone.locator(".join").click();
  await phone.getByText("Switch back to Wi-Fi.").waitFor();
  assert.equal(await phone.locator(".url").getAttribute("href"),"http://foothold-calm-fox.local/");
  await phone.waitForTimeout(350);
  await phone.screenshot({path:"dist/handoff.png",fullPage:true});
  const posts=requests.filter(r=>r.method()==="POST");
  assert.equal(posts.length,1);
  assert.equal(posts[0].url(),url+"join");
  assert.deepEqual([...new URLSearchParams(posts[0].postData()).keys()],["token","ssid","password"]);
  assert(!requests.some(r=>/^https?:/.test(r.url()) && !r.url().startsWith(url)));
  assert.deepEqual(errors,[]);
  for (const [width,height] of [[320,568],[768,1024],[1440,900]]) {
    const p=await browser.newPage({viewport:{width,height},colorScheme:"dark",reducedMotion:"reduce"});
    await p.goto(url);
    await p.locator("summary").click();
    await p.evaluate(() => document.documentElement.style.fontSize="125%");
    assert(await p.evaluate(() => document.body.scrollWidth <= innerWidth));
    if(width===320)await p.screenshot({path:"dist/narrow.png",fullPage:true});
    await p.close();
  }
  const basic = await browser.newPage({javaScriptEnabled:false});
  basic.setDefaultTimeout(5000);
  await basic.goto(url);
  await basic.locator("#ssid").fill("Sample Wi-Fi");
  await basic.locator("#password").fill("12345678");
  await basic.locator(".join").click();
  await basic.getByText("Switch back to Wi-Fi.").waitFor();
  extended = spawn(cli, ["preview", "--port", "0", "--services"]);
  const [withShares] = await once(extended.stdout, "data");
  const secondURL = withShares.toString().match(/http:\/\/127\.0\.0\.1:\d+\//)[0];
  const viewer = await browser.newPage({viewport:{width:375,height:812},hasTouch:true,isMobile:true});
  viewer.setDefaultTimeout(5000);
  await viewer.goto(secondURL);
  await viewer.getByText(/1883, 2283/).waitFor();
  await viewer.screenshot({path:"dist/sharing.png",fullPage:true});
  await viewer.locator("#ssid").fill("Sample Wi-Fi");
  await viewer.locator("#password").fill("12345678");
  await viewer.locator(".join").click();
  const consent = viewer.getByRole("checkbox");
  assert(!await consent.isChecked());
  assert.equal(viewer.url(),secondURL);
  assert(await viewer.evaluate(() => document.body.scrollWidth <= innerWidth));
  await consent.check();
  await viewer.locator(".join").click();
  await viewer.getByText("Switch back to Wi-Fi.").waitFor();
  console.log("Passed boot kit, setup QR, manual entry, service consent, offline requests, handoff and responsive checks.");
} finally {
  extended?.kill();
  server.kill();
  if(browser)await browser.close();
  rmSync(tmp,{recursive:true,force:true});
}
