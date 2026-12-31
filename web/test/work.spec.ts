import type { Page } from "@playwright/test";

import { expect, inspect, named, open, scan, signIn, test } from "./panel";

test("three questions lead to the link of the first user", async ({ page, fresh, t }, info) => {
  await signIn(page, fresh, t);
  await expect(page.getByRole("heading", { name: t("setup") })).toBeVisible();
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/setup.png`, fullPage: true });
  await inspect(page);
  await page.getByRole("group", { name: t("setup.edge") }).getByText(t("yes"), { exact: true }).click();
  await page.getByRole("button", { name: t("setup.build") }).click();
  await expect(page.getByText(t("user.ready"))).toBeVisible({ timeout: 20_000 });
  await expect(page.locator(".copy code").first()).toHaveText(/^https:\/\/.{30,}/);
  const link = await page.locator(".copy code").first().textContent();
  await expect(async () => expect(await scan(page.locator(".qr"))).toBe(link)).toPass();
  await inspect(page);
  await page.getByRole("link", { name: t("next.edge") }).click();
  await expect(page.getByRole("heading", { name: t("join"), exact: true })).toBeVisible();
  // Without a domain, the settings say why a passkey is not possible.
  await open(page, "settings");
  await expect(page.getByRole("button", { name: t("passkey.add") })).toHaveCount(0);
  await expect(page.getByText(t("passkeys.impossible").split(/\[\[|\]\]/)[0]?.trim() ?? "").first()).toBeVisible();
});

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });

test("a user is made, changed, stopped and deleted", async ({ inside: page, t, isMobile }) => {
  const name = `Lark-${isMobile}`;
  await open(page, "users/new");
  await button(page, t("nickname.suggest")).click();
  await expect(page.getByLabel(t("nickname"), { exact: true })).not.toBeEmpty();
  await page.getByLabel(t("nickname"), { exact: true }).fill(name);
  await page.getByText(t("bundle.calls"), { exact: true }).click();
  await button(page, t("user.create")).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  await expect(page.getByText(t("user.ready"))).toBeVisible();

  await button(page, t("edit")).click();
  await page.getByRole("group", { name: t("devices"), exact: true }).getByText(t("other")).click();
  await page.getByLabel(t("devices.unit")).fill("7");
  await button(page, t("save")).click();
  await expect(page.getByText(t("saved"))).toBeVisible();

  await button(page, t("action.pause")).click();
  await inspect(page);
  await page.getByRole("dialog").getByRole("button", { name: t("action.pause") }).click();
  await expect(page.getByText(t("state.paused"))).toBeVisible();
  await expect(page.getByText(t("links.closed"))).toBeVisible();

  await button(page, t("action.delete")).click();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await button(page, t("action.delete")).click();
  await page.getByRole("dialog").getByRole("button", { name: t("action.delete") }).click();
  await expect(page.getByRole("heading", { name: t("menu.users") })).toBeVisible();
  await expect(page.getByRole("link", { name })).toHaveCount(0);
});

test("several users change at once", async ({ inside: page, t }) => {
  await open(page, "users");
  await page.getByLabel(t("search")).fill("Poplar");
  await expect(page.locator("tbody tr")).toHaveCount(1);
  await page.locator("tbody .check").click();
  await button(page, t("action.move")).click();
  await page.getByRole("dialog").getByRole("combobox").selectOption("hard");
  await page.getByRole("dialog").getByRole("button", { name: t("action.move") }).click();
  await expect(page.getByText(t("done"), { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Poplar" }).click();
  await expect(page.getByText(t("user.hasBundle", { name: t("bundle.hard") }))).toBeVisible();
});

test("a new bundle can be made and deleted", async ({ inside: page, t, isMobile }) => {
  const name = `Letters-${isMobile}`;
  await open(page, "users/bundles");
  await button(page, t("bundle.new")).click();
  await page.getByLabel(t("bundle.name")).fill(name);
  await page.getByText("OpenVPN", { exact: true }).click();
  await button(page, t("save")).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  await page.getByRole("button", { name: named(t("delete"), name) }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("delete") }).click();
  await expect(page.getByRole("heading", { name })).toHaveCount(0);
});

test("an advanced change is shown first and can be undone", async ({ inside: page, t }) => {
  await open(page, "services/hysteria2");
  const port = page.getByLabel(t("port.hysteria2"));
  await expect(page.getByText(t("recommended"), { exact: true })).toBeVisible();
  const before = await port.inputValue();
  await port.fill("53");
  await button(page, t("preview")).click();
  await expect(page.getByText(t("error.port"))).toBeVisible();
  await port.fill("23456");
  await button(page, t("preview")).click();
  await expect(page.getByRole("dialog")).toContainText(t("effect.newLinks", { name: "Hysteria 2" }));
  await button(page, t("preview.apply")).click();
  await expect(page.getByText(t("saved"))).toBeVisible();
  await expect(page.getByRole("button", { name: t("recommended.reset") })).toBeVisible();
  await page.locator(".notice").getByRole("button", { name: t("undo") }).click();
  await expect(port).toHaveValue(before);
});

test("shutdown mode asks first", async ({ inside: page, t }) => {
  const card = page.locator(".card.warm");
  await card.getByRole("button").last().click();
  await page.getByRole("dialog").getByRole("button", { name: t("turnOn") }).click();
  await expect(page.getByText(t("shutdown.nowOn"))).toBeVisible();
  await card.getByRole("button", { name: t("turnOff") }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("turnOff") }).click();
  await expect(page.getByText(t("shutdown.nowOff"))).toBeVisible();
});

test("joining a server shows its steps until a window is lit", async ({ inside: page, t }, info) => {
  await open(page, "join");
  await button(page, t("join.make")).click();
  await expect(page.locator(".copy code")).toHaveText(/^curl -fsSL https:.* \| sudo bash -s -- \S+$/);
  await expect(page.getByText(t("step.running"))).toHaveCount(1);
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/join-command.png`, fullPage: true });
  await page.route("**/api/edges/invitations/*", async (route) => {
    const list = (await (await page.request.get(new URL("api/edges", page.url().split("#")[0]).href)).json()) as unknown[];
    await route.fulfill({ json: { used: true, expired: false, edge: list[0] } });
  });
  await expect(page.getByText(t("join.done"))).toBeVisible();
  await expect(page.getByText(t("step.done"))).toHaveCount(4);
  await page.getByLabel(t("reply")).fill("rz1-broken");
  await button(page, t("reply.send")).click();
  await expect(page.getByText(t("error.codeFormat"))).toBeVisible();
});

test("hiding shows its progress, its result and what stays visible", async ({ inside: page, t }, info) => {
  await open(page, "hide");
  let state: object = { hiddenOnly: false, manual: false, running: true, step: "certificate" };
  await page.route("**/api/hiding", (route) => (route.request().method() === "GET" ? route.fulfill({ json: state }) : route.continue()));
  await page.route("**/api/hiding/leaks", (route) => route.fulfill({ json: [{ type: "A", name: "old.example.com" }] }));
  await expect(page.getByText(t("step.running"))).toBeVisible();
  await inspect(page);
  state = { hiddenOnly: false, manual: false, running: false, step: "record", error: { status: 422, code: "cloudflareToken", detail: "x" } };
  await expect(page.getByText(t("error.cloudflareToken"))).toBeVisible();
  state = { domain: "cdn.example.com", hiddenOnly: false, manual: false, running: false };
  await expect(page.getByRole("heading", { name: t("hide.is") })).toBeVisible();
  await button(page, t("leaks")).click();
  await expect(page.getByText("A old.example.com")).toBeVisible();
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/hide-done.png`, fullPage: true });
  await inspect(page);
});

test("the links lead through Iran, unless a user or everybody shall have direct ones", async ({ inside: page, t }) => {
  await open(page, "tunnels");
  const only = page.getByLabel(t("onlyIran"), { exact: true });
  await expect(only).toBeChecked();
  await only.uncheck();
  await button(page, t("preview")).click();
  await expect(page.getByText(t("effect.direct"))).toBeVisible();
  await inspect(page);
  await button(page, t("preview.apply")).click();
  await expect(page.getByText(t("saved"))).toBeVisible();
  await page.reload();
  await expect(only).not.toBeChecked();
  await only.check();
  await button(page, t("preview")).click();
  await button(page, t("preview.apply")).click();
  await open(page, "users/new");
  await expect(page.getByLabel(t("direct"), { exact: true })).not.toBeChecked();
  await inspect(page);
});

test("the server in Iran gets a domain of its own", async ({ inside: page, t, language }, info) => {
  await open(page, "tunnels");
  await page.getByRole("link", { name: t("hide.edge"), exact: true }).click();
  await expect(page.getByRole("heading", { name: t("hide.edge"), exact: true })).toBeVisible();
  await expect(page.getByText(t("hide.edge.shutdown"))).toBeVisible();
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/hide-edge.png`, fullPage: true });
  await inspect(page);
  let asked: { edge: string | null; body: unknown } | undefined;
  let state: object = { hiddenOnly: false, manual: false, running: false };
  await page.route(/\/api\/hiding(\?|$)/, async (route) => {
    const edge = new URL(route.request().url()).searchParams.get("edge");
    if (route.request().method() === "POST") {
      asked = { edge, body: route.request().postDataJSON() as unknown };
      state = { domain: "iran.example.com", hiddenOnly: false, manual: false, running: false, without: 2 };
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({ json: edge ? state : {} });
  });
  await page.getByLabel(t("domain"), { exact: true }).fill("iran.example.com");
  await expect(page.getByLabel(t("hide.edge.only"))).toBeChecked();
  await button(page, t("hide.edge")).click();
  await expect(page.getByRole("heading", { name: t("hide.is") })).toBeVisible();
  expect(asked).toEqual({ edge: page.url().split("/").pop(), body: { domain: "iran.example.com", token: "", hiddenOnly: true } });
  await expect(page.getByText(t("hide.edge.stillSeen"))).toBeVisible();
  await expect(page.getByText(t("hide.without", { n: language === "fa" ? "۲" : "2" }))).toBeVisible();
  await inspect(page);
});

test("a backup can be made, downloaded and restored", async ({ page, fresh, t }) => {
  await signIn(page, fresh, t);
  await button(page, t("setup.build")).click();
  await expect(page.getByText(t("user.ready"))).toBeVisible({ timeout: 20_000 });
  await open(page, "backup");
  const now = page.locator(".card").first();
  await now.getByLabel(t("backup.password"), { exact: true }).fill("short");
  await button(page, t("backup.make")).click();
  await expect(page.getByText(t("error.backupShort"))).toBeVisible();
  await now.getByLabel(t("backup.password"), { exact: true }).fill("twelve letters and more");
  await button(page, t("backup.make")).click();
  await expect(page.getByText(t("backup.made"))).toBeVisible();
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: t("download") }).click()]);
  await page.getByLabel(t("restore.file")).setInputFiles(await file.path());
  await page.getByLabel(t("backup.password.old"), { exact: true }).fill("not the right password");
  await button(page, t("restore")).click();
  await page.getByRole("dialog").getByRole("button", { name: t("restore") }).click();
  await expect(page.getByText(t("error.backupPassword"))).toBeVisible();
});

test("a token is shown once, and the audit log tells about it", async ({ inside: page, t, isMobile }) => {
  const name = `Script-${isMobile}`;
  await open(page, "settings");
  await page.getByLabel(t("tokens.name")).fill(name);
  await button(page, t("tokens.add")).click();
  await expect(page.getByText(t("tokens.once"))).toBeVisible();
  await page.reload();
  await expect(page.getByText(t("tokens.once"))).toHaveCount(0);
  await expect(page.locator(".card").last()).toContainText(t("audit.tokenAdd"));
  await page.getByRole("button", { name: named(t("delete"), name) }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("delete") }).click();
  await expect(page.getByRole("button", { name: named(t("delete"), name) })).toHaveCount(0);
});
