import { defineConfig, devices } from "@playwright/test";

const phone = { viewport: { width: 390, height: 780 }, deviceScaleFactor: 1.5, isMobile: true, hasTouch: true };

/** Takes the pictures of the guides from the demo: make pictures. */
export default defineConfig<{ language: "fa" | "en" }>({
  testDir: "pictures",
  outputDir: "../test-results",
  globalSetup: "./test/build.ts",
  reporter: "list",
  use: { ...devices["Desktop Chrome"], ignoreHTTPSErrors: true, bypassCSP: true, colorScheme: "light", viewport: { width: 1100, height: 760 } },
  projects: [
    { name: "fa", use: { language: "fa" } },
    { name: "en", use: { language: "en" } },
    { name: "fa-phone", use: { ...phone, language: "fa" } },
    { name: "en-phone", use: { ...phone, language: "en" } },
  ],
});
