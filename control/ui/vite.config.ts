import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";
import solid from "vite-plugin-solid";

export default defineConfig({
  plugins: [solid(), viteSingleFile()],
  // control/dev/main.dart
  server: { proxy: { "/stompi.": "http://127.0.0.1:8080", "/pedals": "http://127.0.0.1:8080" } },
});
