import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";
import solid from "vite-plugin-solid";

export default defineConfig({
  plugins: [solid(), viteSingleFile()],
  server: { proxy: { "/stompi.": "http://127.0.0.1:8080" } }, // control/dev/main.dart
});
