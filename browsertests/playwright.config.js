// Einstellungen der Browser-Tests. Aufruf und Aufbau: siehe README.md.
import { defineConfig, devices } from "@playwright/test";

const ci = !!process.env.CI;

export default defineConfig({
  testDir: "tests",
  outputDir: "ergebnisse/laeufe",
  globalSetup: "./hilfen/bauen.js",
  // Jeder Test startet seinen eigenen Server, deshalb geht alles gleichzeitig.
  fullyParallel: true,
  forbidOnly: ci,
  // Kein Wiederholen: Ein Test, der nur manchmal klappt, soll auffallen.
  retries: 0,
  timeout: 30_000,
  expect: { timeout: 10_000 },
  reporter: ci
    ? [["list"], ["github"], ["html", { open: "never", outputFolder: "ergebnisse/bericht" }]]
    : [["list"]],
  use: {
    ...devices["Desktop Chrome"],
    locale: "de-DE",
    timezoneId: "Europe/Berlin",
    screenshot: "only-on-failure",
  },
});
