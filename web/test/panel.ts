import { type ChildProcess, spawn } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { test as base, expect, type Locator, type Page } from "@playwright/test";
import jsQR from "jsqr";
import { PNG } from "pngjs";

import en from "../src/i18n/en.json" with { type: "json" };
import fa from "../src/i18n/fa.json" with { type: "json" };
import { demo } from "./build";

export { expect };
export type Key = keyof typeof fa;
type Language = "fa" | "en";

export class Panel {
  constructor(
    readonly address: string,
    readonly dir: string,
  ) {}

  /** The key of the certificate, for a browser that must trust it. */
  get pin() {
    return readFileSync(join(this.dir, "pin"), "utf8");
  }
}

async function freePort(): Promise<number> {
  return new Promise((resolve) => {
    const server = createServer().listen(0, "127.0.0.1", () => {
      const address = server.address();
      server.close(() => resolve(typeof address === "object" && address ? address.port : 0));
    });
  });
}

async function start(mode: "fresh" | "full", give: (panel: Panel) => Promise<void>) {
  const dir = mkdtempSync(join(tmpdir(), "panel-"));
  const port = await freePort();
  let output = "";
  const program: ChildProcess = spawn(demo, [join(dir, "data"), String(port), mode], { stdio: ["ignore", "pipe", "pipe"] });
  program.stderr?.on("data", (text: Buffer) => (output += text.toString()));
  const host = mode === "full" ? "panel.localhost" : "127.0.0.1";
  try {
    await expect(async () => {
      if (program.exitCode !== null) throw new Error(`the demo has stopped: ${output}`);
      const { connect } = await import("node:net");
      await new Promise<void>((resolve, reject) => {
        const socket = connect(port, "127.0.0.1", () => {
          socket.destroy();
          resolve();
        });
        socket.on("error", reject);
      });
    }).toPass({ timeout: 30_000 });
    await give(new Panel(`https://${host}:${port}/demo/`, join(dir, "data")));
  } finally {
    program.kill("SIGINT");
    rmSync(dir, { recursive: true, force: true });
  }
}

interface Options {
  language: Language;
  /** The text of a key in the language of the project, up to its first value. */
  t: (key: Key, values?: Record<string, string>) => string;
  /** A page of the furnished panel, signed in. */
  inside: Page;
  fresh: Panel;
}

export const test = base.extend<Options, { panel: Panel }>({
  language: ["fa", { option: true }],
  panel: [async ({}, give) => start("full", give), { scope: "worker" }],
  fresh: async ({}, give) => start("fresh", give),
  t: async ({ language }, give) => {
    await give((key, values = {}) => (language === "fa" ? fa : en)[key].replace(/\{(\w+)\}/g, (_, name: string) => values[name] ?? ""));
  },
  page: async ({ page, language }, give) => {
    const problems: string[] = [];
    page.on("pageerror", (error) => problems.push(error.message));
    page.on("console", (message) => {
      if (message.type() === "error" && !message.text().startsWith("Failed to load resource")) problems.push(message.text());
    });
    await page.addInitScript((x) => {
      if (!localStorage.getItem("language")) localStorage.setItem("language", x);
    }, language);
    await give(page);
    expect(problems, "messages in the console").toEqual([]);
  },
  inside: async ({ page, panel, t }, give) => {
    await signIn(page, panel, t);
    await give(page);
  },
});

export async function signIn(page: Page, panel: Panel, t: Options["t"]) {
  await page.goto(panel.address);
  await page.getByLabel(t("username")).fill("admin");
  await page.getByLabel(t("password"), { exact: true }).fill("correct horse battery");
  await page.getByRole("button", { name: t("signIn"), exact: true }).click();
  await expect(page.locator("#content")).toBeVisible();
}

export async function open(page: Page, route: string) {
  await page.evaluate((hash) => (location.hash = hash), `#/${route}`);
  await expect(page.locator("#content h1")).toBeVisible();
}

/** Checks what every page owes its readers. */
export async function inspect(page: Page) {
  const report = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(report.violations.map((v) => `${v.id}: ${v.nodes.map((n) => `${n.target.join(" ")} ${n.failureSummary}`).join("; ")}`)).toEqual([]);
  const faults = await page.evaluate(() => {
    const found: string[] = [];
    const root = document.documentElement;
    if (root.scrollWidth > innerWidth + 1) {
      const wide = [...document.querySelectorAll("body *")].find((e) => e.getBoundingClientRect().right > innerWidth + 1 || e.getBoundingClientRect().left < -1);
      found.push(`wider than the window: ${wide?.outerHTML.slice(0, 160)}`);
    }
    for (const e of document.querySelectorAll<HTMLElement>("body *")) {
      const own = [...e.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim());
      if (own && e.offsetParent && parseFloat(getComputedStyle(e).fontSize) < 14) found.push(`small text: ${e.outerHTML.slice(0, 120)}`);
    }
    // Links inside a sentence are the exception that the guidelines allow.
    for (const e of document.querySelectorAll<HTMLElement>("button, select, .button, .link, .menu a, .tabs a, .find, .tool, .check, .choice, summary")) {
      const box = e.getBoundingClientRect();
      if (box.width === 0 || e.closest(".skip") || e.classList.contains("ask")) continue;
      if (box.height < 43.5) found.push(`low target ${box.height}: ${e.outerHTML.slice(0, 120)}`);
    }
    return found;
  });
  expect(faults).toEqual([]);
}

/** The name of a small button in a list, such as "Delete: Lark". */
export const named = (action: string, what: string) => new RegExp(`^${action}\\s*: ${what}$`);

/** Reads a QR code from the screen, as the camera of a phone does. */
export async function scan(code: Locator) {
  // The bar at the bottom of a phone must not cover the code.
  await code.evaluate((element) => element.scrollIntoView({ block: "center" }));
  const { data, width, height } = PNG.sync.read(await code.screenshot());
  return jsQR(new Uint8ClampedArray(data), width, height)?.data;
}

/** Waits until the server has counted the devices for the first time. */
export async function counted(page: Page, t: Options["t"]) {
  await expect(async () => {
    await page.reload();
    await expect(page.locator("#content").getByText(t("devices.relayed").replace("{n}", "").trim()).first()).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 40_000 });
}
