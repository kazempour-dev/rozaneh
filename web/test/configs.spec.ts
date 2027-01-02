import { expect, open, test } from "./panel";

test("the owner names the links and makes a configuration by hand", async ({ inside: page, t, language }) => {
  await open(page, "services/configs");
  await page.getByLabel(t("names.brand"), { exact: true }).fill("@example");
  await page.getByLabel(t("names.website"), { exact: true }).fill("https://t.me/example");
  await expect(page.getByText("@example - VLESS REALITY", { exact: true })).toBeVisible();
  await page.getByRole("radio", { name: t("configs.manual") }).check();
  await page.getByRole("button", { name: t("own.add") }).click();
  await page.getByLabel(t("own.name"), { exact: true }).fill("Mine");
  await page.getByLabel(t("own.protocol"), { exact: true }).selectOption("trojan");
  await page.getByLabel(t("own.transport"), { exact: true }).selectOption("websocket");
  // WebSocket leaves no choice but TLS, and every such way needs a path.
  await expect(page.getByLabel(t("own.security"), { exact: true }).locator("option")).toHaveCount(1);
  await expect(page.getByLabel(t("own.path"), { exact: true })).toHaveValue(/^\/\w+/);
  await page.getByRole("button", { name: t("preview") }).click();
  await expect(page.getByText(t("effect.manual"))).toBeVisible();
  await page.getByRole("button", { name: t("preview.apply") }).click();
  await expect(page.getByText(t("saved"))).toBeVisible();

  await open(page, "users");
  await page.getByRole("link", { name: "نسترن" }).click();
  await page.getByText(t("links.each"), { exact: true }).click();
  await expect(page.getByText(/^@example - Mine/).first()).toBeVisible();
  await expect(page.getByText("@example - VLESS REALITY")).toHaveCount(0);
  const link = await page.locator(".copy code").first().textContent();
  await page.goto(`${link}?lang=${language}`);
  await expect(page.getByRole("link", { name: "@example", exact: true })).toHaveAttribute("href", "https://t.me/example");
  await page.goBack();

  await open(page, "services/configs");
  await page.getByRole("button", { name: t("undo.last") }).click();
  await expect(page.getByRole("radio", { name: t("configs.automatic") })).toBeChecked();
  await expect(page.getByLabel(t("names.brand"), { exact: true })).toHaveValue("");
});

test("a user gets a chosen username and password", async ({ inside: page, t, isMobile, language }) => {
  const name = `sara${language}${isMobile ? "1" : "2"}`;
  await open(page, "users/new");
  await page.getByLabel(t("nickname"), { exact: true }).fill(name);
  await page.getByText(t("user.more"), { exact: true }).click();
  await page.getByLabel(t("username"), { exact: true }).fill(name);
  await page.getByLabel(t("password"), { exact: true }).fill(`My.Pass@${name}`);
  await page.getByRole("button", { name: t("user.create") }).click();
  await expect(page.locator("dd").getByText(name, { exact: true })).toBeVisible();

  await open(page, "services/openconnect");
  await page.getByRole("link", { name: new RegExp(`${name}$`) }).click();
  const field = page.getByLabel(t("username"), { exact: true });
  await expect(field).toHaveValue(name);
  await field.fill(`${name}x`);
  await page.getByRole("button", { name: t("save"), exact: true }).click();
  await expect(page.locator("dd").getByText(`${name}x`, { exact: true })).toBeVisible();

  await open(page, "users/new");
  await page.getByLabel(t("nickname"), { exact: true }).fill("other");
  await page.getByText(t("user.more"), { exact: true }).click();
  await page.getByLabel(t("username"), { exact: true }).fill(`${name}x`);
  await page.getByRole("button", { name: t("user.create") }).click();
  await expect(page.getByText(t("error.taken"))).toBeVisible();
});

test("the owner puts the tunnels in order", async ({ inside: page, t }) => {
  await open(page, "tunnels");
  await page.getByText(`${t("tunnelMode")}: ${t("tunnelMode.automatic")}`).click();
  await page.getByRole("radio", { name: t("tunnelMode.manual") }).check();
  const tunnels = page.locator("li.own");
  const backpack = tunnels.filter({ has: page.getByLabel(t("path.backpack"), { exact: true }) });
  for (let i = 0; i < 3; i++) await backpack.getByRole("button", { name: t("tunnel.up") }).click();
  await expect(tunnels.first().getByLabel(t("path.backpack"), { exact: true })).toBeVisible();
  await backpack.getByLabel(t("tunnel.carrier"), { exact: true }).selectOption("http");
  await backpack.getByLabel(t("tunnel.port"), { exact: true }).fill("22");
  await page.getByRole("button", { name: t("save"), exact: true }).click();
  await expect(page.getByText(t("error.port"))).toBeVisible();
  await backpack.getByLabel(t("tunnel.port"), { exact: true }).fill("4444");
  await page.getByRole("button", { name: t("save"), exact: true }).click();

  await page.getByText(`${t("tunnelMode")}: ${t("tunnelMode.manual")}`).click();
  await expect(tunnels.first().getByLabel(t("tunnel.port"), { exact: true })).toHaveValue("4444");
  await page.getByRole("radio", { name: t("tunnelMode.automatic") }).check();
  await page.getByRole("button", { name: t("save"), exact: true }).click();
  await expect(page.getByText(`${t("tunnelMode")}: ${t("tunnelMode.automatic")}`)).toBeVisible();
});

test("a phone shows the same pictures and words as a computer", async ({ inside: page, t }) => {
  await open(page, "");
  await expect(page.locator(".wall .bricks")).toBeVisible();
  await expect(page.locator(".window .pane").first()).toBeVisible();
  expect(await page.locator(".window .pane").count()).toBeGreaterThan(4);
  await open(page, "settings");
  await page.getByRole("button", { name: t("signOut") }).last().click();
  await expect(page.locator(".gate .pane")).toBeVisible();
  await expect(page.getByText(t("wall.motto"))).toBeVisible();
});

test("a guide shows pictures in the size of the device", async ({ inside: page, language, isMobile }) => {
  for (const guide of ["setup", "users", "iran-server"]) {
    await open(page, `help/${guide}`);
    const pictures = page.locator("article img");
    for (const picture of await pictures.all()) {
      await picture.scrollIntoViewIfNeeded();
      await expect.poll(() => picture.evaluate((image: HTMLImageElement) => image.naturalWidth)).toBeGreaterThan(0);
    }
    const widths = await pictures.evaluateAll((images) => images.map((image) => (image as HTMLImageElement).naturalWidth));
    expect(widths.length, `${guide} in ${language}`).toBeGreaterThan(1);
    // A phone of 390 pixels at one and a half times its size.
    if (isMobile) expect(Math.max(...widths)).toBeLessThanOrEqual(600);
    else expect(Math.max(...widths)).toBeGreaterThan(700);
  }
});
