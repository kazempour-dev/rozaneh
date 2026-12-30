import { defineConfig, devices } from "@playwright/test";

const desktop = { ...devices["Desktop Chrome"], viewport: { width: 1220, height: 916 } };
const account = /sign-in\.spec/;
const phone = { ...devices["Pixel 7"], viewport: { width: 390, height: 844 } };

export default defineConfig<{ language: "fa" | "en" }>({
  testDir: "test",
  outputDir: "../test-results",
  globalSetup: "./test/build.ts",
  forbidOnly: true,
  workers: 4,
  reporter: "list",
  use: { ignoreHTTPSErrors: true, trace: "retain-on-failure" },
  projects: [
    // These tests change the account itself, so they have a panel of their own.
    { name: "account", testMatch: account, fullyParallel: false, use: { ...desktop, language: "en" } },
    { name: "fa-light-desktop", testIgnore: account, use: { ...desktop, language: "fa", colorScheme: "light" } },
    { name: "en-dark-desktop", testIgnore: account, use: { ...desktop, language: "en", colorScheme: "dark" } },
    { name: "fa-dark-phone", testIgnore: account, use: { ...phone, language: "fa", colorScheme: "dark" } },
    { name: "en-light-phone", testIgnore: account, use: { ...phone, language: "en", colorScheme: "light" } },
  ],
});
