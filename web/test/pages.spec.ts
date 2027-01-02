import { counted, expect, inspect, open, test } from "./panel";

const routes = ["", "users", "users/new", "users/bundles", "users/plans", "services", "services/configs", "services/traffic", "services/openconnect", "services/reality", "services/amneziawg", "services/dns", "services/telegram", "tunnels", "join", "hide", "health", "bot", "backup", "settings", "settings/security", "settings/advanced", "settings/log", "help"];

test("every page is readable, in reach and complete", async ({ inside: page, language }, info) => {
  test.slow();
  for (const route of routes) {
    await test.step(route || "overview", async () => {
      await open(page, route);
      await expect(page.locator("html")).toHaveAttribute("dir", language === "fa" ? "rtl" : "ltr");
      await page.waitForLoadState("networkidle");
      await expect(page.locator("#content")).not.toContainText(/\{\w+\}|\[\[/);
      for (const box of await page.locator("details > summary").all()) await box.click();
      await page.evaluate(() => scrollTo(0, 0));
      await info.attach(route || "overview", { body: await page.screenshot({ fullPage: true, path: `../test-results/pages/${info.project.name}/${(route || "overview").replaceAll("/", "-")}.png` }), contentType: "image/png" });
      await inspect(page);
    });
  }
});

test("the guides open inside the panel with their pictures", async ({ inside: page, t }) => {
  test.slow();
  await open(page, "help");
  const guides = await page.locator('#content a[href^="#/help/"]').evaluateAll((links) => links.map((link) => link.getAttribute("href")?.slice(2) ?? ""));
  expect(guides).toHaveLength(13);
  for (const guide of guides) {
    await test.step(guide, async () => {
      await open(page, guide);
      const pictures = page.locator("#content img");
      for (const picture of await pictures.all()) {
        await picture.scrollIntoViewIfNeeded();
        await expect(picture).not.toHaveJSProperty("naturalWidth", 0);
      }
      await inspect(page);
    });
  }
  await open(page, "users");
  await page.getByRole("link", { name: t("guide.open") }).click();
  await expect(page.locator("#content h1")).toContainText(t("menu.users"));
});

test("the list of users tells how many devices come through Iran", async ({ inside: page, t }) => {
  test.slow();
  await open(page, "users");
  await counted(page, t);
});

test("the sign-in page", async ({ page, panel, t }, info) => {
  await page.goto(panel.address);
  await expect(page.getByRole("heading", { name: t("signIn") })).toBeVisible();
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/sign-in.png` });
  await inspect(page);
  const password = page.getByLabel(t("password"), { exact: true });
  await password.fill("wrong");
  await page.getByRole("button", { name: t("secret.show") }).click();
  await expect(password).toHaveAttribute("type", "text");
  await page.getByLabel(t("username")).fill("admin");
  await page.getByRole("button", { name: t("signIn"), exact: true }).click();
  await expect(page.getByText(t("error.wrongLogin"))).toBeVisible();
});

test("the language and the theme can be changed everywhere", async ({ inside: page, language, isMobile }) => {
  const other = language === "fa" ? "en" : "fa";
  await page.locator(`button[lang="${other}"]`).click();
  await expect(page.locator("html")).toHaveAttribute("lang", other);
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", other);
  await open(page, "settings");
  for (const [theme, accent, colour] of [
    ["dark", "lapis", "rgb(15, 18, 38)"],
    ["light", "lapis", "rgb(245, 246, 252)"],
    ["light", "turquoise", "rgb(243, 248, 248)"],
    ["dark", "turquoise", "rgb(11, 27, 30)"],
    ["dark", "violet", "rgb(21, 15, 34)"],
    ["light", "violet", "rgb(248, 246, 252)"],
  ] as const) {
    await page.locator(`input[name$="-theme"]`).nth(["system", "light", "dark"].indexOf(theme)).check();
    await page.locator(`input[name$="-accent"]`).nth(["lapis", "turquoise", "violet"].indexOf(accent)).check();
    await expect(page.locator("body")).toHaveCSS("background-color", colour);
    await open(page, "");
    await page.waitForLoadState("networkidle");
    await inspect(page);
    await open(page, "settings");
  }
  await page.reload();
  await expect(page.locator("body")).toHaveCSS("background-color", "rgb(248, 246, 252)");
  // The menu is at the bottom of a phone and beside the page on a computer.
  const menu = await page.locator(".menu").boundingBox();
  expect(menu?.width).toBe(isMobile ? 390 : 216);
});

test("technical words explain themselves with a finger and with a keyboard", async ({ inside: page, t }) => {
  await open(page, "services/reality");
  await page.getByRole("button", { name: `${t("why")} ${t("port.reality")}` }).click();
  const button = page.getByRole("button", { name: t("term.ask", { word: t("term.port") }) });
  await expect(button).toHaveCount(1);
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByText(t("term.port.is"))).toBeVisible();
  await button.click();
  await expect(page.getByText(t("term.port.is"))).toBeHidden();
});

test("large text and full explanations stay in reach", async ({ inside: page, t }) => {
  test.slow();
  await open(page, "settings");
  await page.getByText(t("look.text.large"), { exact: true }).click();
  await expect(page.getByText(t("look.accent.help"))).toBeHidden();
  await page.getByText(t("look.help.full"), { exact: true }).click();
  await expect(page.getByText(t("look.accent.help"))).toBeVisible();
  await expect(page.getByRole("button", { name: t("why") })).toHaveCount(0);
  for (const route of ["", "users", "users/new", "services", "tunnels", "settings", "settings/advanced"]) {
    await open(page, route);
    await page.waitForLoadState("networkidle");
    await inspect(page);
  }
});

test("every page is found by its tab and by a word", async ({ inside: page, t, language, isMobile }) => {
  await page.locator(".menu a", { hasText: t("menu.settings") }).click();
  const tabs = page.locator(".tabs a");
  await expect(tabs).toHaveCount(6);
  await tabs.filter({ hasText: t("menu.backup") }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(t("menu.backup"));
  await expect(tabs.filter({ hasText: t("menu.backup") })).toHaveAttribute("aria-current", "page");

  if (isMobile) await page.getByRole("button", { name: t("find") }).click();
  else await page.keyboard.press("Control+k");
  const words = page.getByRole("dialog").getByRole("searchbox");
  await expect(words).toBeFocused();
  await words.fill(language === "fa" ? "رمز عبور" : "password");
  await expect(page.getByRole("dialog").getByRole("link").first()).toContainText(t("tab.security"));
  await inspect(page);
  // With the letters of an Arabic keyboard.
  await words.fill("ياس");
  await expect(page.getByRole("dialog").getByRole("link")).toHaveCount(1);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("یاس");
  await page.goBack();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(t("menu.backup"));
});

test("the first page tells what is left to do, and can stop telling it", async ({ inside: page, t, language }) => {
  await open(page, "");
  await expect(page.locator(".numbers li")).toHaveCount(4);
  await expect(page.getByRole("heading", { name: t("steps"), exact: true })).toBeVisible();
  await page.getByRole("link", { name: t("attention.users") }).first().click();
  await expect(page.getByRole("button", { name: t("filter.ended") })).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("tbody tr")).toHaveCount(2);
  await expect(page.locator(".tabs a")).toHaveCount(3);
  await open(page, "");
  await page.getByRole("button", { name: t("steps.hide") }).click();
  await expect(page.getByRole("heading", { name: t("steps"), exact: true })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("heading", { name: t("helpers"), exact: true })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", language);
});

test("the panel arrives small, and a page that was seen comes back at once", async ({ inside: page, t }) => {
  const sizes = await page.evaluate(() => performance.getEntriesByType("resource").map((e) => e as PerformanceResourceTiming).filter((e) => /\.(js|css)$/.test(e.name)).map((e) => [e.encodedBodySize, e.decodedBodySize] as const));
  const sent = sizes.reduce((sum, [n]) => sum + n, 0);
  expect(sent).toBeGreaterThan(50_000);
  expect(sent).toBeLessThan(200_000);
  await open(page, "users");
  await expect(page.locator("tbody tr").first()).toBeVisible();
  await open(page, "");
  await page.route("**/api/users", () => {});
  await page.evaluate(() => (location.hash = "#/users"));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(t("menu.users"));
  await expect(page.locator("tbody tr").first()).toBeVisible();
});
