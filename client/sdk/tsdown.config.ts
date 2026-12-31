import { defineConfig } from "tsdown";
import { writePublishedPackage } from "./scripts/published-package.ts";

export default defineConfig({
  entry: {
    index: "src/index.ts",
    account: "src/account/index.ts",
    device: "src/device/index.ts",
    pairing: "src/pairing/index.ts",
    server: "src/server/index.ts",
  },
  format: "esm",
  platform: "neutral",
  target: "es2023",
  tsconfig: "tsconfig.build.json",
  dts: true,
  clean: true,
  deps: { alwaysBundle: [/^@opendesk\//], neverBundle: ["jose", "valibot"] },
  hooks: { "build:done": writePublishedPackage },
});
