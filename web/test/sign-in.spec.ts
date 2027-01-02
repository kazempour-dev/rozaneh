import { createHmac } from "node:crypto";
import { chromium } from "@playwright/test";

import { expect, named, open, signIn, test } from "./panel";

/** A one-time code as an authenticator app makes it (RFC 6238). */
function code(key: string, at = Date.now()): string {
  const bits = [...key.replace(/=+$/, "")].map((c) => "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(c).toString(2).padStart(5, "0")).join("");
  const secret = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const hash = createHmac("sha1", secret).update(counter).digest();
  const offset = (hash[19] ?? 0) & 15;
  return String((hash.readUInt32BE(offset) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

test("one-time codes and recovery codes", async ({ inside: page, panel, t }) => {
  await open(page, "settings/security");
  await page.getByRole("button", { name: t("totp.start") }).click();
  const key = (await page.locator(".copy code").first().textContent()) ?? "";
  await page.getByLabel(t("totp.code")).fill(code(key));
  await page.getByRole("button", { name: t("turnOn") }).click();
  const recovery = (await page.locator(".codes code").first().textContent()) ?? "";
  expect(recovery.length).toBeGreaterThan(8);

  await open(page, "settings");
  await page.getByRole("button", { name: t("signOut") }).click();
  // Somebody without the password finds the way to the recovery codes too.
  await page.getByRole("button", { name: t("signIn.recovery") }).click();
  await expect(page.getByLabel(t("signIn.recovery.label"))).toBeVisible();
  await page.getByRole("button", { name: t("back") }).click();
  await page.getByLabel(t("username")).fill("admin");
  await page.getByLabel(t("password"), { exact: true }).fill("correct horse battery");
  await page.getByRole("button", { name: t("signIn"), exact: true }).click();
  // The code of this half minute was used to switch the codes on; it works only once.
  await page.getByLabel(t("signIn.code.label")).fill(code(key));
  await page.getByRole("button", { name: t("signIn"), exact: true }).click();
  await expect(page.getByText(t("error.wrongLogin"))).toBeVisible();
  await page.getByRole("button", { name: t("signIn.noCode") }).click();
  await page.getByLabel(t("username")).fill("admin");
  await page.getByLabel(t("signIn.recovery.label")).fill(recovery);
  await page.getByRole("button", { name: t("signIn"), exact: true }).click();
  await expect(page.locator(".frame")).toBeVisible();

  await open(page, "settings/security");
  await page.getByRole("button", { name: t("turnOff") }).click();
  await page.getByRole("dialog").getByRole("button", { name: t("turnOff") }).click();
  await expect(page.getByRole("button", { name: t("totp.start") })).toBeVisible();
  await page.context().clearCookies();
  await signIn(page, panel, t);
});

test("a passkey is added, used, renamed and removed", async ({ panel, t, language }) => {
  // Browsers offer passkeys only on trusted certificates, so this one knows the key of the panel.
  const browser = await chromium.launch({ args: [`--ignore-certificate-errors-spki-list=${panel.pin}`] });
  try {
    const page = await browser.newPage({ ignoreHTTPSErrors: false });
    await page.addInitScript((x) => localStorage.setItem("language", x), language);
    const devtools = await page.context().newCDPSession(page);
    await devtools.send("WebAuthn.enable");
    await devtools.send("WebAuthn.addVirtualAuthenticator", {
      options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
    });
    await signIn(page, panel, t);
    await open(page, "settings/security");
    await page.getByLabel(t("passkey.name")).fill("Phone");
    await page.getByRole("button", { name: t("passkey.add") }).click();
    await expect(page.getByText(t("passkey.added"))).toBeVisible();

    await open(page, "settings");
    await page.getByRole("button", { name: t("signOut") }).click();
    await page.getByRole("button", { name: t("signIn.passkey") }).click();
    await expect(page.locator(".frame")).toBeVisible();

    await open(page, "settings/security");
    await page.getByRole("button", { name: named(t("rename"), "Phone") }).click();
    await page.getByLabel(t("passkey.name")).first().fill("Laptop");
    await page.getByRole("button", { name: t("save"), exact: true }).click();
    await page.getByRole("button", { name: named(t("delete"), "Laptop") }).click();
    await expect(page.getByRole("dialog")).toContainText(t("passkey.remove.last"));
    await page.getByRole("dialog").getByRole("button", { name: t("delete") }).click();
    await expect(page.getByRole("button", { name: named(t("delete"), "Laptop") })).toHaveCount(0);
  } finally {
    await browser.close();
  }
});
