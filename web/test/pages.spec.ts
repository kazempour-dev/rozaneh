import { counted, expect, inspect, open, test } from "./panel";

const routes = ["", "users", "users/new", "users/bundles", "users/plans", "services", "services/configs", "services/traffic", "services/openconnect", "services/reality", "services/amneziawg", "services/dns", "services/telegram", "tunnels", "join", "hide", "health", "bot", "backup", "settings", "help", "more"];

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
  expect(guides).toHaveLength(12);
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
  const select = page.locator("select").first();
  for (const [theme, colour] of [["dark", "rgb(12, 29, 33)"], ["light", "rgb(242, 246, 245)"]] as const) {
    await select.selectOption(theme);
    await expect(page.locator("body")).toHaveCSS("background-color", colour);
  }
  if (isMobile) await expect(page.locator(".bar")).toBeVisible();
});

test("technical words explain themselves with a finger and with a keyboard", async ({ inside: page, t }) => {
  await open(page, "services/reality");
  const button = page.getByRole("button", { name: t("term.ask", { word: t("term.port") }) });
  await expect(button).toHaveCount(1);
  await button.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByText(t("term.port.is"))).toBeVisible();
  await button.click();
  await expect(page.getByText(t("term.port.is"))).toBeHidden();
});
