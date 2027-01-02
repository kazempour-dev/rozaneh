import type { Locator, Page } from "@playwright/test";

import { counted, open, signIn, test } from "../test/panel";

const phone = { width: 390, height: 780 };
const nickname = "سپیدار";

const folder = (isMobile: boolean) => `../docs/images/${isMobile ? "phone/" : ""}`;
// The menu of a phone stays at the bottom of the screen and would cover the middle of a long picture.
const style = ".menu { display: none !important; }";

test("pictures of the furnished panel", async ({ inside: page, language, browser, t, isMobile }) => {
  test.slow();
  const ready = async (on: Page) => {
    await on.waitForLoadState("networkidle");
    await on.waitForFunction(() => [...document.images].every((image) => image.naturalWidth > 0));
    await on.evaluate(() => scrollTo(0, 0));
  };
  const take = async (name: string, on: Page = page, fullPage = false) => {
    await ready(on);
    await on.screenshot({ path: `${folder(isMobile)}${language}-${name}.png`, fullPage, style: fullPage && isMobile ? style : undefined });
  };
  const part = async (name: string, what: Locator) => {
    await ready(page);
    await what.screenshot({ path: `${folder(isMobile)}${language}-${name}.png`, style });
  };
  await open(page, "users");
  await counted(page, t);
  for (const [route, name] of [
    ["", "overview"], ["users", "users"], ["users/new", "user-new"], ["services", "services"], ["users/plans", "plans"], ["services/traffic", "traffic"], ["services/dns", "dns"],
    ["tunnels", "tunnels"], ["join", "join"], ["hide", "hide"], ["health", "health"], ["backup", "backup"], ["settings", "settings"],
  ] as const) {
    await open(page, route);
    await take(name, page, ["dns", "join", "hide", "backup"].includes(name));
  }

  await open(page, "services/configs");
  const card = (title: string) => page.locator("section.card").filter({ has: page.getByRole("heading", { name: title, exact: true }) });
  await page.getByLabel(t("names.brand"), { exact: true }).fill("@mychannel");
  await page.getByLabel(t("names.website"), { exact: true }).fill("https://t.me/mychannel");
  await part("names", card(t("names")));
  await page.getByRole("radio", { name: t("configs.both") }).check();
  await page.getByRole("button", { name: t("own.add") }).click();
  await part("own", card(t("own")));

  await open(page, "bot");
  await page.getByLabel(t("bot.token"), { exact: true }).fill("1:demo");
  await page.getByRole("button", { name: t("bot.connect.do"), exact: true }).click();
  await page.getByText(t("bot.works"), { exact: true }).waitFor();
  await page.getByText(t("bot.connected")).waitFor({ state: "hidden", timeout: 30_000 });
  await take("bot");

  await open(page, "tunnels");
  const measured = page.locator("details").filter({ hasText: t("test.text") });
  await measured.locator("summary").click();
  await part("tunnel-test", measured);
  const choice = page.locator("details").filter({ hasText: `${t("tunnelMode")}: ` });
  await choice.locator("summary").click();
  await page.getByRole("radio", { name: t("tunnelMode.manual") }).check();
  await part("tunnel-choice", choice);

  await open(page, "users");
  await page.getByRole("link", { name: nickname }).click();
  await page.locator(".qr img").first().waitFor();
  await take("user");
  const proxy = card(t("service.telegram"));
  await proxy.locator("summary").first().click();
  await part("telegram", proxy);

  // These two are pictures of a phone already.
  if (!isMobile) {
    const link = await page.locator(".copy code").first().textContent();
    const context = await browser.newContext({ ignoreHTTPSErrors: true, viewport: phone, deviceScaleFactor: 1.5, isMobile: true });
    const mobile = await context.newPage();
    await mobile.goto(`${link}?lang=${language}&device=android`);
    await take("connect", mobile, true);
    await mobile.locator(".kit a").click();
    await take("kit", mobile, true);
    await context.close();
  }
  await open(page, "settings");
  await page.getByRole("button", { name: t("signOut") }).last().click();
  await page.getByRole("heading", { name: t("signIn") }).waitFor();
  await take("sign-in");
});

test("a picture of the three questions", async ({ page, fresh, t, language, isMobile }) => {
  await signIn(page, fresh, t);
  await page.getByRole("heading", { name: t("setup") }).waitFor();
  await page.screenshot({ path: `${folder(isMobile)}${language}-setup.png`, fullPage: isMobile });
});
