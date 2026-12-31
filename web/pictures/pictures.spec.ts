import type { Page } from "@playwright/test";

import { counted, open, signIn, test } from "../test/panel";

const phone = { width: 390, height: 780 };
const nickname = "سپیدار";

test("pictures of the furnished panel", async ({ inside: page, language, browser, t }) => {
  test.slow();
  const take = async (name: string, on: Page = page, fullPage = false) => {
    await on.waitForLoadState("networkidle");
    await on.waitForFunction(() => [...document.images].every((image) => image.naturalWidth > 0));
    await on.evaluate(() => scrollTo(0, 0));
    await on.screenshot({ path: `../docs/images/${language}-${name}.png`, fullPage });
  };
  await open(page, "users");
  await counted(page, t);
  for (const [route, name] of [
    ["", "overview"], ["users", "users"], ["users/new", "user-new"], ["services", "services"], ["services/dns", "dns"],
    ["tunnels", "tunnels"], ["join", "join"], ["hide", "hide"], ["health", "health"], ["backup", "backup"], ["settings", "settings"],
  ] as const) {
    await open(page, route);
    await take(name, page, ["dns", "join", "hide", "backup"].includes(name));
  }
  await open(page, "users");
  await page.getByRole("link", { name: nickname }).click();
  await page.locator(".qr img").waitFor();
  await take("user");

  const link = await page.locator(".copy code").first().textContent();
  const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: phone, deviceScaleFactor: 1.5, isMobile: true });
  const mobile = await context.newPage();
  await mobile.goto(`${link}?lang=${language}&device=android`);
  await take("connect", mobile, true);
  await mobile.locator(".kit a").click();
  await take("kit", mobile, true);
  await context.close();
  await open(page, "settings");
  await page.getByRole("button", { name: t("signOut") }).last().click();
  await page.getByRole("heading", { name: t("signIn") }).waitFor();
  await take("sign-in");
});

test("a picture of the three questions", async ({ page, fresh, t, language }) => {
  await signIn(page, fresh, t);
  await page.getByRole("heading", { name: t("setup") }).waitFor();
  await page.screenshot({ path: `../docs/images/${language}-setup.png` });
});
