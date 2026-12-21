// Exercise the actual directory handler on a loopback-only sample appliance.
import { capture } from "./capture.mjs";
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { resolve } from "node:path";

const server = spawn(resolve("dist/foothold"), ["preview", "--home", "--port", "0"]);
let browser;
try {
  const [start] = await once(server.stdout, "data");
  const url = start.toString().match(/http:\/\/127\.0\.0\.1:\d+\//)[0];
  browser = await chromium.launch({channel: "chrome",headless:true});
  const problems=[];
  const sizes = [
    [390,844,"light","home"], [1024,900,"light","home-wide"],
    [320,720,"dark","home-narrow"], [768,1024,"dark","home-dark"]
  ];
  for (const [width,height,colorScheme,filename] of sizes) {
    const context=await browser.newContext({viewport:{width,height},isMobile:width<500,hasTouch:width<500,
      colorScheme,deviceScaleFactor:width===390?2:1,reducedMotion:width===320?"reduce":"no-preference"});
    const p=await context.newPage();
    p.setDefaultTimeout(5000);
    p.on("pageerror", e=>problems.push(e.message));
    await context.route("**/*",route=>{
      if(!route.request().url().startsWith(url)) {
        problems.push(route.request().url());
        return route.abort();
      }
      return route.continue();
    });
    // HTTP on .local is normally an insecure context. Exercise selection-based copy.
    await p.addInitScript(()=>Object.defineProperty(navigator,"clipboard",{value:undefined}));
    const res=await p.goto(url);
    assert.equal(res.status(),200);
    assert.equal(res.headers()["cache-control"],"no-store");
    assert.match(res.headers()["content-security-policy"],/frame-ancestors 'none'/);
    const link=name=>p.getByRole("link",{name});
    assert.equal(await link("Open Jellyfin").getAttribute("href"),"http://foothold-calm-fox.local:8096/");
    assert.equal(await link("Open Immich").getAttribute("href"),"http://foothold-calm-fox.local:2283/");
    assert.equal(await p.locator("#service-1883 a").count(),0);
    assert.equal(await p.locator("#address-1883").textContent(),"foothold-calm-fox.local:1883");
    const product=p.locator(".case");
    assert.equal(await product.getAttribute("src"),"/case.webp");
    assert(await product.evaluate(img=>img.complete && img.naturalWidth>0));
    if (filename==="home") await p.locator("summary").click();
    await capture(p,filename);
    if (filename==="home") await p.locator("summary").click();
    const copy=p.getByRole("button",{name:"Copy MQTT address"});
    await copy.click();
    await p.getByText("Address copied.",{exact:true}).waitFor();
    await p.locator("summary").click();
    assert.equal(await p.locator("#tv-address").innerText(),"http://192.168.1.42:8096");
    await p.evaluate(()=>{ document.execCommand=()=>false; });
    await p.getByRole("button",{name:"Copy TV address"}).click();
    await p.getByText(/Address selected/).waitFor();
    assert.equal(await p.evaluate(()=>getSelection().toString()),"http://192.168.1.42:8096");
    if (width===320) await p.evaluate(()=>document.documentElement.style.fontSize="125%");
    assert(await p.evaluate(()=>document.body.scrollWidth<=innerWidth));
    await link("Refresh services").click();
    await p.getByText(/No changes/).waitFor();
    // Model a signed update while the TV instructions are open.
    await p.route(url+"services", async route=>{
      const res=await route.fetch();
      const body=(await res.text()).replace(/<li id="service-1883"[^>]*>[\s\S]*?<\/li>/,"");
      await route.fulfill({response:res,body});
    });
    await link("Refresh services").click();
    await p.getByText("Services updated.",{exact:true}).waitFor();
    assert.equal(await p.locator("#service-1883").count(),0);
    assert(await p.locator("#tv-address").isVisible());
    assert.equal(await p.locator("#directory li").count(),2);
    await context.close();
  }
  const plain=await browser.newPage({javaScriptEnabled:false});
  await plain.goto(url);
  assert(await plain.locator("#open-2283").isVisible());
  assert(await plain.locator("#address-1883").isVisible());
  assert(await plain.locator(".copy").first().isHidden());
  await plain.locator("summary").focus();
  await plain.keyboard.press("Enter");
  assert(await plain.locator("#tv-address").isVisible());
  assert.deepEqual(problems,[]);
  console.log("Directory passed desktop, phone, dark mode, copy fallback, live removal and no-JavaScript checks.");
} finally {
  server.kill();
  if(browser) await browser.close();
}
