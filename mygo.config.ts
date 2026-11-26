import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "Gohole",
  identifier: "com.gohole.app",
  version: "1.0.0",
  copyright: "Copyright © 2026 Gohole",
  publisher: "Gohole",
  license: "MIT",
  windows: {
    displayName: "Gohole",
    installDirName: "Gohole",
  },
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // Mobile (Android / iOS) configuration:
  android: {
    permissions: [
      "INTERNET",
      "ACCESS_NETWORK_STATE",
      "READ_EXTERNAL_STORAGE",
      "WRITE_EXTERNAL_STORAGE",
    ],
  },
});
