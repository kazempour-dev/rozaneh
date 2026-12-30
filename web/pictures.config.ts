import { defineConfig, devices } from "@playwright/test";

/** Takes the pictures of the guides from the demo: make pictures. */
export default defineConfig<{ language: "fa" | "en" }>({
  testDir: "pictures",
  outputDir: "../test-results",
  globalSetup: "./test/build.ts",
  reporter: "list",
  use: { ...devices["Desktop Chrome"], ignoreHTTPSErrors: true, colorScheme: "light", viewport: { width: 1100, height: 760 } },
  projects: [
    { name: "fa", use: { language: "fa" } },
    { name: "en", use: { language: "en" } },
  ],
});
