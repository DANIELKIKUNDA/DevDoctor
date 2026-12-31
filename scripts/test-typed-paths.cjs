// The path is still a draft. Changing language must not submit or lose it.
const {chromium} = require(process.env.DEVDOCTOR_PLAYWRIGHT_MODULE || 'playwright-core');
const assert = require('node:assert/strict');
const path = require('node:path');

(async () => {
  const [url, root] = process.argv.slice(2);
  const browser = await chromium.launch({headless: true, executablePath: process.env.DEVDOCTOR_CHROMIUM_PATH});
  try {
    const page = await browser.newPage();
    const submitted = [];
    page.on('request', req => {
      if (/\/api\/(pick|place|new|setup|check)$/.test(req.url())) submitted.push(req.url());
    });
    for (const [button, input] of [['#existing', '#path'], ['#new', '#place']]) {
      await page.goto(url);
      await page.click(button);
      const draft = path.join(root, 'Mon école');
      await page.fill(input, draft);
      for (let n = 0; n < 2; n++) {
        const old = await page.locator('h1').innerText();
        await page.click('#lang');
        await page.waitForFunction(previous => document.querySelector('h1')?.innerText !== previous, old);
        assert.equal(await page.inputValue(input), draft);
      }
    }
    assert.deepEqual(submitted, []);
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
