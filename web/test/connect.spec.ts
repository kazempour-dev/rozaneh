import type { BrowserContext, Page } from "@playwright/test";

import enTexts from "../../internal/connect/text/en.json" with { type: "json" };
import faTexts from "../../internal/connect/text/fa.json" with { type: "json" };
import { expect, inspect, open, scan, test } from "./panel";

type Text = keyof typeof faTexts;
const texts = (language: string) => (key: Text) => (language === "fa" ? faTexts : enTexts)[key];

/** Opens the connect page of a user, as the user does: with nothing but the link. */
async function visit(inside: Page, language: string) {
  await open(inside, "users");
  await inside.getByRole("link", { name: "سپیدار" }).click();
  const link = await inside.locator(".copy code").first().textContent();
  await inside.goto(`${link}?lang=${language}`);
}

test("the connect page leads from one way to the next", async ({ inside: page, language, isMobile }, info) => {
  const c = texts(language);
  await visit(page, language);
  await expect(page.locator("html")).toHaveAttribute("dir", language === "fa" ? "rtl" : "ltr");
  await inspect(page);
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/connect.png`, fullPage: true });

  const last = page.getByRole("link", { name: c("next.first") });
  let ways = 1;
  for (; !(await last.isVisible()); ways++) {
    await expect(page.locator(".button.main").first()).toBeVisible();
    await page.getByRole("link", { name: c("next") }).click();
    await page.waitForURL(new RegExp(`way=${ways}`));
  }
  expect(ways).toBeGreaterThan(2);

  for (const device of ["android", "ios", "windows", "macos", "linux"]) {
    await page.getByLabel(c("device")).selectOption(device);
    await page.waitForURL(new RegExp(`device=${device}`));
    await expect(page.getByLabel(c("device"))).toHaveValue(device);
    await inspect(page);
  }
  if (!isMobile) return;
  await page.getByRole("link", { name: c("language") }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", language === "fa" ? "en" : "fa");
});

test("the connect page works without scripts", async ({ inside, language, browser }) => {
  const c = texts(language);
  await visit(inside, language);
  const context = await browser.newContext({ javaScriptEnabled: false, ignoreHTTPSErrors: true });
  const page = await context.newPage();
  await page.goto(inside.url());
  await page.getByLabel(c("device")).selectOption("windows");
  await page.getByRole("button", { name: c("device.show") }).click();
  await expect(page.getByLabel(c("device"))).toHaveValue("windows");
  await page.getByRole("link", { name: c("kit.go") }).click();
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: c("kit.save.plain") }).click();
  expect((await download).suggestedFilename()).toBe("notes.html");
  await context.close();
});

/** Opens a saved kit in a browser that has no network at all. */
async function offline(context: BrowserContext, file: string) {
  await context.setOffline(true);
  const page = await context.newPage();
  const requests: string[] = [];
  page.on("request", (request) => {
    if (!/^(file|data|blob):/.test(request.url())) requests.push(request.url());
  });
  await page.goto(`file://${file}`);
  return { page, requests };
}

for (const password of ["", "a word for the drawer"]) {
  test(`the shutdown kit opens offline ${password ? "with" : "without"} a password`, async ({ inside, language, browser }, info) => {
    const c = texts(language);
    await visit(inside, language);
    await inside.getByRole("link", { name: c("kit.go") }).click();
    await inspect(inside);
    if (password) {
      await inside.getByLabel(c("kit.password")).fill("short");
      await inside.getByRole("button", { name: c("kit.save") }).click();
      await expect(inside.getByText(c("kit.password.short"))).toBeVisible();
      await inside.getByLabel(c("kit.password")).fill(password);
    }
    const download = inside.waitForEvent("download");
    await inside.getByRole("button", { name: c("kit.save") }).click();
    const file = info.outputPath("notes.html");
    await (await download).saveAs(file);

    const { colorScheme, viewport, isMobile } = info.project.use;
    const context = await browser.newContext({ colorScheme, viewport, isMobile });
    const { page, requests } = await offline(context, file);
    if (password) {
      await expect(page.locator("body")).not.toContainText("://");
      await page.getByLabel(c("kit.file.unlock")).fill("not the password");
      await page.getByRole("button", { name: c("kit.file.open") }).click();
      await expect(page.getByText(c("kit.file.wrong"))).toBeVisible();
      await inspect(page);
      await page.getByLabel(c("kit.file.unlock")).fill(password);
      await page.getByRole("button", { name: c("kit.file.open") }).click();
    }
    await expect(page.getByRole("heading", { name: c("kit.file.title") })).toBeVisible();
    const items = page.locator("section details");
    // REALITY, XHTTP and Trojan, and the proxy of Telegram, each through Iran.
    expect(await items.count()).toBe(4);
    for (const item of await items.all()) await item.locator("summary").click();
    const first = items.first();
    await expect(first.locator("textarea")).toHaveValue(/\S{20,}/);
    expect(await scan(first.locator(".qr"))).toBe(await first.locator("textarea").inputValue());
    const telegram = items.last();
    const proxy = await telegram.locator("textarea").inputValue();
    expect(proxy).toMatch(/^tg:\/\/proxy\?/);
    expect(await scan(telegram.locator(".qr"))).toBe(proxy);
    await expect(telegram.locator("a")).toHaveAttribute("href", proxy);
    // The file must not tell whose it is.
    expect(await page.content()).not.toContain("سپیدار");
    await inspect(page);
    if (!password) await page.screenshot({ path: `../test-results/pages/${info.project.name}/kit.png` });
    await page.getByRole("button", { name: c("copy"), exact: true }).first().click();
    await expect(page.getByRole("button", { name: c("copied") })).toBeVisible();
    expect(requests).toEqual([]);
    await context.close();
  });
}
