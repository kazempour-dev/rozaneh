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
  await expect(async () => expect(await scan(page.locator(".qr").first())).toBe(link)).toPass();
  await inspect(page);
  await page.getByRole("link", { name: t("next.edge") }).click();
  await expect(page.getByRole("heading", { name: t("join"), exact: true })).toBeVisible();
  // Without a domain, the settings say why a passkey is not possible.
  await open(page, "settings/security");
  await expect(page.getByRole("button", { name: t("passkey.add") })).toHaveCount(0);
  await expect(page.getByText(t("passkeys.impossible").split(/\[\[|\]\]/)[0]?.trim() ?? "").first()).toBeVisible();
});

test("a user gets a proxy for Telegram alone", async ({ inside: page, t, language }) => {
  await open(page, "users");
  await page.getByRole("link", { name: "نسترن" }).click();
  const card = page.locator("section.card").filter({ has: page.getByRole("heading", { name: t("service.telegram"), exact: true }) });
  await card.locator("summary").first().click();
  const link = (await card.locator(".copy code").first().textContent()) ?? "";
  expect(link).toMatch(/^tg:\/\/proxy\?server=[^&]+&port=\d+&secret=ee[0-9a-f]{34,}$/);
  await expect(async () => expect(await scan(card.locator(".qr").first())).toBe(link)).toPass();
  await inspect(page);
  const personal = await page.locator(".copy code").first().textContent();
  await page.goto(`${personal}?lang=${language}`);
  await expect(page.locator(".telegram a.main").first()).toHaveAttribute("href", link);
  await page.locator(".telegram summary").first().click();
  await inspect(page);
});

const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });

test("the panel shows who is connected, with which devices, and since when the others are gone", async ({ inside: page, t, language }) => {
  test.slow();
  const digits = (n: number) => (language === "fa" ? "۰۱۲۳۴۵۶۷۸۹"[n] : String(n)) ?? "";
  await open(page, "users");
  const row = (name: string) => page.getByRole("row", { name });
  // The panel asks the cores every 20 seconds.
  await expect(row("نسترن")).toContainText(t("seen.now"), { timeout: 30_000 });
  await expect(row("یاس")).toContainText(t("seen.never"));
  await expect(row("Poplar")).toContainText(language === "fa" ? "آخرین اتصال: ۵ ساعت پیش" : "Last online: 5 hours ago");
  await page.getByLabel(t("sort"), { exact: true }).selectOption("seen");
  const names = page.locator(".people .name");
  await expect(names.nth(2)).toHaveText("Poplar");

  await page.getByRole("link", { name: "نسترن" }).click();
  const list = page.locator(".gadgets li");
  await expect(list).toHaveCount(2);
  await expect(list.first()).toContainText(t("device.app", { app: "v2rayNG", system: t("system.android") }));
  await expect(list.first()).toContainText(t("device.relayed"));
  await expect(list.last()).toContainText(t("device.direct"));
  await expect(page.getByText(t("devices.now", { n: digits(2), all: digits(3) }))).toBeVisible();
  await button(page, `${t("why")} ${t("devices.online")}`).click();
  await expect(page.getByText(t("devices.about"))).toBeVisible();
});

test("a user is made, changed, stopped and deleted", async ({ inside: page, t, isMobile }) => {
  const name = `Lark-${isMobile}`;
  await open(page, "users/new");
  await button(page, t("nickname.suggest")).click();
  await expect(page.getByLabel(t("nickname"), { exact: true })).not.toBeEmpty();
  await page.getByLabel(t("nickname"), { exact: true }).fill(name);
  await page.getByText(t("user.more"), { exact: true }).click();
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
  await button(page, t("bulk.start")).click();
  await page.locator("tbody .check").click();
  await inspect(page);
  await button(page, t("action.move")).click();
  await page.getByRole("dialog").getByRole("combobox").selectOption("hard");
  await page.getByRole("dialog").getByRole("button", { name: t("action.move") }).click();
  await expect(page.getByText(t("done"), { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Poplar" }).click();
  await expect(page.getByText(t("user.hasBundle", { name: t("bundle.hard") }))).toBeVisible();
});

test("a link is shown and a user renewed without leaving the list", async ({ inside: page, t }) => {
  await open(page, "users");
  const row = page.locator("tbody tr", { hasText: "سپیدار" });
  await row.getByRole("button", { name: named(t("user.link"), "سپیدار") }).click();
  const sheet = page.getByRole("dialog");
  const link = (await sheet.locator(".copy code").textContent()) ?? "";
  expect(link).toMatch(/^https:\/\/.{30,}/);
  await expect(async () => expect(await scan(sheet.locator(".qr"))).toBe(link)).toPass();
  await inspect(page);
  await sheet.getByRole("button", { name: t("close") }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);

  let asked: unknown;
  await page.route("**/api/users/actions", async (route) => {
    asked = route.request().postDataJSON();
    await route.fulfill({ status: 204 });
  });
  await row.getByRole("button", { name: named(t("action.renew"), "سپیدار") }).click();
  await page.getByRole("dialog").getByLabel(t("span.unit")).fill("45");
  await page.getByRole("dialog").getByRole("button", { name: t("action.renew") }).click();
  await expect(page.getByText(t("done"), { exact: true })).toBeVisible();
  expect(asked).toMatchObject({ action: "renew", days: 45 });
});

test("a plan fills the form, and several users are made at once", async ({ inside: page, t, language, isMobile }) => {
  const plan = `Month-${isMobile}`;
  await open(page, "users/plans");
  await button(page, t("plan.new")).click();
  await page.getByLabel(t("plan.name")).fill(plan);
  await page.getByLabel(t("quota.unit")).fill("70");
  await page.getByLabel(t("span.unit")).fill("45");
  await expect(page.getByLabel(t("span.later"))).toBeChecked();
  await inspect(page);
  await button(page, t("save")).click();
  await expect(page.getByRole("heading", { name: plan })).toBeVisible();

  await open(page, "users/new");
  await page.getByText(plan, { exact: true }).click();
  await expect(page.getByLabel(t("quota.unit"))).toHaveValue("70");
  await expect(page.getByLabel(t("span.unit"))).toHaveValue("45");
  await expect(page.getByLabel(t("span.later"))).toBeChecked();
  await page.getByLabel(t("nickname"), { exact: true }).fill(`Team-${isMobile}`);
  await page.getByText(t("user.more"), { exact: true }).click();
  await page.getByLabel(t("count"), { exact: true }).fill("3");
  await expect(page.getByLabel(t("username"), { exact: true })).toBeHidden();
  await button(page, t("users.create", { n: language === "fa" ? "۳" : "3" })).click();
  await expect(page.locator(".copy code")).toHaveCount(3);
  await inspect(page);
  const links = await page.locator(".copy code").allTextContents();
  expect(new Set(links).size).toBe(3);
  await page.getByRole("link", { name: `Team-${isMobile} 2`, exact: true }).click();
  await expect(page.getByText(t("user.waits", { n: language === "fa" ? "۴۵" : "45" })).first()).toBeVisible();

  // The user stays in waiting when something else is changed.
  await button(page, t("edit")).click();
  await page.getByRole("group", { name: t("devices"), exact: true }).getByText(language === "fa" ? "۵" : "5", { exact: true }).click();
  await button(page, t("save")).click();
  await expect(page.getByText(t("saved"))).toBeVisible();
  await expect(page.getByText(t("user.waits", { n: language === "fa" ? "۴۵" : "45" })).first()).toBeVisible();

  await open(page, "users/plans");
  await page.getByRole("button", { name: named(t("delete"), plan) }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("delete") }).click();
  await expect(page.getByRole("heading", { name: plan })).toHaveCount(0);
});

test("the owner chooses what the server carries", async ({ inside: page, t }) => {
  await open(page, "services/traffic");
  await expect(page.getByLabel(t("iranSites.direct"))).toBeChecked();
  await expect(page.getByLabel(t("torrents.block"))).toBeChecked();
  await page.getByLabel(t("iranSites.direct")).uncheck();
  await page.getByLabel(t("torrents.block")).uncheck();
  await page.getByLabel(t("nameFilter.what")).selectOption("ads");
  await button(page, t("preview")).click();
  for (const effect of ["effect.iranByVPN", "effect.torrents", "effect.filter"] as const) await expect(page.getByRole("dialog")).toContainText(t(effect));
  await button(page, t("preview.apply")).click();
  await expect(page.getByText(t("saved"))).toBeVisible();
  await page.reload();
  await expect(page.getByLabel(t("nameFilter.what"))).toHaveValue("ads");
  await expect(page.getByLabel(t("torrents.block"))).not.toBeChecked();
  await button(page, t("undo.last")).click();
  await expect(page.getByLabel(t("torrents.block"))).toBeChecked();
  await expect(page.getByLabel(t("nameFilter.what"))).toHaveValue("none");
});

test("a bot is connected, gets an admin and choices, and leaves", async ({ inside: page, t }, info) => {
  await open(page, "bot");
  await page.getByLabel(t("bot.token"), { exact: true }).fill("9:wrong");
  await button(page, t("bot.connect.do")).click();
  await expect(page.getByText(t("error.botToken"))).toBeVisible();
  await page.getByLabel(t("bot.token"), { exact: true }).fill("1:right");
  await button(page, t("bot.connect.do")).click();
  await expect(page.getByText(t("bot.works"), { exact: true })).toBeVisible();
  await expect(page.getByText(t("bot.admins.none"))).toBeVisible();
  await button(page, t("bot.invite")).click();
  const link = page.locator(".copy code");
  await expect(link).toHaveText(/^https:\/\/t\.me\/my_rozaneh_bot\?start=\S{30,}$/);
  await expect(async () => expect(await scan(page.locator(".qr").first())).toBe(await link.textContent())).toPass();
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/bot-on.png`, fullPage: true });
  await inspect(page);
  await page.getByLabel(t("bot.backups"), { exact: true }).check();
  await button(page, t("save")).click();
  await expect(page.getByText(t("saved"))).toBeVisible();
  await page.reload();
  await expect(page.getByLabel(t("bot.backups"), { exact: true })).toBeChecked();
  await expect(page.getByText(t("bot.sentAt.never"))).toBeVisible();
  await button(page, t("bot.disconnect")).click();
  await page.getByRole("dialog").getByRole("button", { name: t("bot.disconnect") }).click();
  await expect(page.getByRole("heading", { name: t("bot.connect"), exact: true })).toBeVisible();
});

test("every tunnel is shown, also when an old server in Iran does not know it", async ({ inside: page, t }, info) => {
  await open(page, "tunnels");
  const backpack = page.locator("#content").getByText("BackPack", { exact: true });
  await expect(backpack.first()).toBeVisible();
  await expect(page.getByText(t("path.missing.old"))).toHaveCount(0);
  await page.route("**/api/edges", async (route) => {
    const list = (await (await route.fetch()).json()) as { selects: boolean; version: string; paths: { id: string }[]; tunnels: { kind: string }[] }[];
    await route.fulfill({ json: list.map((e) => ({ ...e, selects: false, version: "0.1.5", paths: e.paths.filter((p) => p.id !== "backpack"), tunnels: e.tunnels.filter((c) => c.kind !== "backpack") })) });
  });
  await page.reload();
  await expect(backpack.first()).toBeVisible();
  await expect(page.getByText(t("path.missing.old")).first()).toBeVisible();
  await expect(page.getByRole("link", { name: t("edge.old.do") })).toBeVisible();
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/tunnels-old.png`, fullPage: true });
  await inspect(page);
});

test("a server in Iran is updated from the panel", async ({ inside: page, t }, info) => {
  let update: object | undefined;
  let asked = 0;
  let change: object = { behind: true, version: "0.2.0", obeys: false };
  await page.route("**/api/edges", async (route) => {
    const list = (await (await route.fetch()).json()) as object[];
    await route.fulfill({ json: list.map((e) => ({ ...e, ...change, update })) });
  });
  await page.route("**/api/edges/*/update", async (route) => {
    asked++;
    update = { state: "downloading", version: "9.0.0", percent: 42 };
    await route.fulfill({ status: 204 });
  });
  await open(page, "tunnels");
  await expect(page.getByText(t("edge.behind.last"))).toBeVisible();
  await expect(button(page, t("edge.update"))).toHaveCount(0);

  change = { behind: true, version: "0.3.0", obeys: true };
  await page.reload();
  await expect(page.getByText(t("edge.behind"))).toBeVisible();
  await button(page, t("edge.update")).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText(t("edge.update.text"))).toBeVisible();
  await dialog.getByRole("button", { name: t("edge.update") }).click();
  await expect(page.getByText(t("update.state.downloading", { version: "9.0.0" }))).toBeVisible();
  expect(asked).toBe(1);
  await expect(button(page, t("edge.update"))).toHaveCount(0);
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/edge-update.png`, fullPage: true });
  await inspect(page);

  update = { state: "failed", version: "9.0.0", percent: 0, error: "no signature" };
  await expect(page.getByText(t("update.state.failed", { version: "9.0.0" }))).toBeVisible({ timeout: 15_000 });
  await expect(button(page, t("edge.update"))).toBeVisible();
  change = { behind: false };
  await expect(button(page, t("edge.update"))).toHaveCount(0, { timeout: 15_000 });
});

test("the test of the tunnels gives their order", async ({ inside: page, t }, info) => {
  let sent: { tunnels: { kind: string; on: boolean }[] } | undefined;
  let tests = 0;
  await page.route("**/api/edges/*/test", async (route) => {
    tests++;
    await route.fulfill({ status: 204 });
  });
  await page.route("**/api/edges/*/tunnels", async (route) => {
    sent = route.request().postDataJSON() as typeof sent;
    await route.fulfill({ status: 204 });
  });
  await open(page, "tunnels");
  await page.getByText(t("test"), { exact: true }).click();
  const rows = page.locator("details", { hasText: t("test.text") }).locator("tbody tr");
  await expect(rows).toHaveCount(6);
  await expect(rows.first()).toContainText(t("path.backpack"));
  await expect(rows.last()).toContainText(t("path.dns"));
  await page.screenshot({ path: `../test-results/pages/${info.project.name}/edge-test.png`, fullPage: true });
  await inspect(page);
  await button(page, t("test.do")).click();
  await expect.poll(() => tests).toBe(1);
  await button(page, t("test.apply")).click();
  await expect.poll(() => sent?.tunnels.map((c) => c.kind)).toEqual(["backpack", "gost", "rathole", "gost-ws", "hysteria2", "dns"]);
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
  await page.getByText(t("user.more"), { exact: true }).click();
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
  await open(page, "settings/advanced");
  await page.getByLabel(t("tokens.name")).fill(name);
  await button(page, t("tokens.add")).click();
  await expect(page.getByText(t("tokens.once"))).toBeVisible();
  await page.reload();
  await expect(page.getByText(t("tokens.once"))).toHaveCount(0);
  await open(page, "settings/log");
  await expect(page.locator(".card").last()).toContainText(t("audit.tokenAdd"));
  await open(page, "settings/advanced");
  await page.getByRole("button", { name: named(t("delete"), name) }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("delete") }).click();
  await expect(page.getByRole("button", { name: named(t("delete"), name) })).toHaveCount(0);
});
