import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./tests/unit",
  outputDir: "./tests/artifacts/unit",
  fullyParallel: true,
  workers: 2,
});
