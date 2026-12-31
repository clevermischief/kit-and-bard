// Dedicated static Vite build for studio.kitandbard.com.
// Keeps self-hosted dist/app/ completely untouched (zero added bytes).
import { paraglideVitePlugin } from "@inlang/paraglide-js";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import type { Plugin } from "vite";
import { defineConfig } from "vite";

function hostedStudioAssets(): Plugin {
  return {
    name: "kb-hosted-studio-assets",
    generateBundle() {
      this.emitFile({
        type: "asset",
        fileName: "_headers",
        source: [
          "/*",
          "  X-Content-Type-Options: nosniff",
          "  Referrer-Policy: no-referrer",
          "  Cross-Origin-Opener-Policy: same-origin",
          "  Cross-Origin-Embedder-Policy: credentialless",
          "  Content-Security-Policy: default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self' blob:; font-src 'self'; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'",
          "",
        ].join("\n"),
      });
      this.emitFile({
        type: "asset",
        fileName: "_redirects",
        source: "/* /studio-hosted.html 200\n",
      });
    },
  };
}

export default defineConfig({
  plugins: [
    hostedStudioAssets(),
    paraglideVitePlugin({
      project: "./project.inlang",
      outdir: "./src/lib/paraglide",
      strategy: ["baseLocale"],
    }),
    tailwindcss(),
    svelte(),
  ],
  build: {
    outDir: "dist/studio-hosted",
    emptyOutDir: true,
    assetsDir: "assets",
    assetsInlineLimit: (file) => (/\.woff2?$/.test(file) ? false : undefined),
    rollupOptions: {
      input: {
        studio: "studio-hosted.html",
        sw: "src/studio-hosted-sw.ts",
      },
      output: {
        entryFileNames: (chunk) =>
          chunk.name === "sw" ? "studio-sw.js" : "assets/[name]-[hash].js",
      },
    },
  },
});
