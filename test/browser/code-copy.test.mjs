import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { chromium } from "playwright";

test("copy buttons handle rendered code and skip plugin diagrams", async (t) => {
  const browser = await chromium.launch({ channel: process.env.BROWSER_CHANNEL });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async (value) => { window.copiedText = value; } },
    });
  });
  await page.route("http://localhost/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path !== "/") {
      const asset = new URL("../../internal/site/static" + path, import.meta.url);
      return route.fulfill({
        body: await readFile(asset),
        contentType: path.endsWith(".css") ? "text/css" : "text/javascript",
      });
    }
    await route.fulfill({
      contentType: "text/html",
      body: `<link rel="stylesheet" href="/css/app.css">
        <body data-code-copy-buttons="${new URL(route.request().url()).searchParams.get("copy") ?? "true"}">
        <main class="prose">
          <div data-kumbuka-plugin="me.kumbuka.syntax-highlighting" data-kumbuka-module="chroma" data-kumbuka-code-block>
            <pre class="chroma"><code><span class="line"><span class="cl"><span class="k">if</span> a &lt; b {
</span></span><span class="line"><span class="cl">}
</span></span></code></pre>
          </div>
          <pre><code>  plain &amp; simple
</code></pre>
          <pre data-kumbuka-copy="false"><code>plain output</code></pre>
          <div data-kumbuka-code-block data-kumbuka-plugin="me.kumbuka.syntax-highlighting" data-kumbuka-copy="false"><pre><code>highlighted output</code></pre></div>
          <div data-kumbuka-plugin="me.kumbuka.mermaid"><pre><code>graph LR</code></pre></div>
        </main>
        <script type="module">
          import { setupMarkdownEnhancements } from "/js/features/markdown.js";
          setupMarkdownEnhancements();
        </script>`,
    });
  });

  await page.goto("http://localhost/");
  const buttons = page.getByRole("button", { name: "Copy code to clipboard" });
  assert.equal(await buttons.count(), 2);
  assert.equal(await page.locator('[data-kumbuka-plugin="me.kumbuka.mermaid"] button').count(), 0);

  assert.equal(await page.locator('[data-kumbuka-copy="false"] button, .code-block:has(pre[data-kumbuka-copy="false"]) button').count(), 0);

  const highlighted = page.locator("[data-kumbuka-code-block]").first();
  await highlighted.locator("pre").hover();
  await highlighted.getByRole("button").click();
  assert.equal(await page.evaluate(() => window.copiedText), "if a < b {\n}\n");
  assert.equal(await buttons.first().textContent(), "Copied");

  await buttons.first().focus();
  await page.keyboard.press("Tab");
  assert.equal(await buttons.last().evaluate((el) => el === document.activeElement), true);
  await page.keyboard.press("Enter");
  assert.equal(await page.evaluate(() => window.copiedText), "  plain & simple\n");
  assert.equal(await buttons.last().textContent(), "Copied");
  await page.waitForFunction(() =>
    [...document.querySelectorAll(".code-copy-button")].every((el) => el.textContent === "Copy")
  );
  await page.goto("http://localhost/?copy=false");
  assert.equal(await page.locator("pre > code").count(), 5);
  assert.equal(await buttons.count(), 0);
});
