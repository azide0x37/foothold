import assert from "node:assert/strict";

// Only the loopback CLI adds a warning. Keep it on the interactive demo
// and show the device layout in the documentation. Leave CSP in force.
export async function capture(page, name) {
  const warning = page.locator(".demo, .preview");
  assert(await warning.isVisible());
  await warning.evaluate(el => { el.hidden = true; });
  try {
    assert(!/Demo only|Preview with sample/i.test(await page.locator("body").innerText()));
    await page.screenshot({path:"dist/" + name + ".png", fullPage:true, animations:"disabled"});
  } finally {
    await warning.evaluate(el => { el.hidden = false; });
  }
  assert(await warning.isVisible());
}
