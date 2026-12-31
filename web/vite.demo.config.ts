// Dedicated static Vite build for demo.kitandbard.com.
// Keeps self-hosted dist/app/ completely untouched (zero added bytes).
import { paraglideVitePlugin } from "@inlang/paraglide-js";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import type { Plugin } from "vite";
import { defineConfig } from "vite";
import { DEMO_ART, renderCoverSVG, renderIconSVG } from "./src/lib/demo/art.ts";

function demoStaticAssets(): Plugin {
  return {
    name: "kb-demo-static-assets",
    generateBundle() {
      for (const spec of DEMO_ART) {
        const cover = renderCoverSVG(spec);
        const icon = renderIconSVG(spec);
        this.emitFile({ type: "asset", fileName: `demo-art/${spec.coverHash}.svg`, source: cover });
        this.emitFile({ type: "asset", fileName: `demo-art/${spec.iconHash}.svg`, source: icon });
        this.emitFile({ type: "asset", fileName: `demo-art/${spec.id}.svg`, source: cover });
        this.emitFile({ type: "asset", fileName: `demo-art/${spec.id}-icon.svg`, source: icon });
      }
      this.emitFile({
        type: "asset",
        fileName: "_headers",
        source: [
          "/*",
          "  X-Content-Type-Options: nosniff",
          "  Referrer-Policy: no-referrer",
          "  X-Frame-Options: SAMEORIGIN",
          "  Content-Security-Policy: default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self' https://kitandbard.com",
          "",
          "/demo-art/*",
          "  Cache-Control: public, max-age=31536000, immutable",
          "",
        ].join("\n"),
      });
      this.emitFile({
        type: "asset",
        fileName: "_redirects",
        source: [
          "/api/v1/artwork/:hash/tile1 /demo-art/:hash.svg 200",
          "/api/v1/artwork/:hash /demo-art/:hash.svg 200",
          "/api/herald/v1/art/:id /demo-art/:id.svg 200",
          "/jukebox/* /demo-jukebox.html 200",
          "/* /demo.html 200",
          "",
        ].join("\n"),
      });
    },
  };
}

export default defineConfig({
  plugins: [
    demoStaticAssets(),
    paraglideVitePlugin({
      project: "./project.inlang",
      outdir: "./src/lib/paraglide",
      strategy: ["baseLocale"],
    }),
    tailwindcss(),
    svelte(),
  ],
  build: {
    outDir: "dist/demo",
    emptyOutDir: true,
    assetsDir: "assets",
    assetsInlineLimit: (file) => (/\.woff2?$/.test(file) ? false : undefined),
    rollupOptions: {
      input: {
        demo: "demo.html",
        jukebox: "demo-jukebox.html",
      },
    },
  },
});
