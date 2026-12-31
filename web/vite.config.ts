import { readFileSync } from "node:fs";
import { paraglideVitePlugin } from "@inlang/paraglide-js";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";
import manifest from "./public/manifest.json" with { type: "json" };

// All palettes use the same installed app ID, scope, icons and black launch background.
function installManifests(): Plugin {
  const files = new Map<string, string>();
  for (const [theme, color] of Object.entries({ dark: "#161d24", dim: "#050607" })) {
    const screenshots = manifest.screenshots.map((shot) => ({
      ...shot,
      src: shot.src.replace(".png", `-${theme}.png`),
    }));
    files.set(
      `/${theme}/manifest.json`,
      JSON.stringify({ ...manifest, theme_color: color, screenshots }),
    );
  }
  return {
    name: "kb-install-manifests",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const data = files.get(req.url ?? "");
        if (!data) return next();
        res.setHeader("Content-Type", "application/manifest+json");
        res.end(data);
      });
    },
    generateBundle() {
      for (const [url, source] of files)
        this.emitFile({ type: "asset", fileName: url.slice(1), source });
    },
  };
}

// Preload the Latin body and heading fonts so text never reflows.
// Other subsets still load on demand through unicode-range.
const PRELOAD_FONTS = /^assets\/(inter|plus-jakarta-sans)-latin-wght-normal-[\w-]+\.woff2$/;

function preloadFonts(): Plugin {
  return {
    name: "kb-preload-fonts",
    transformIndexHtml: {
      order: "post",
      handler(_html, ctx) {
        const files = Object.keys(ctx.bundle ?? {}).filter((f) => PRELOAD_FONTS.test(f));
        return files.map((f) => ({
          tag: "link",
          attrs: { rel: "preload", as: "font", type: "font/woff2", href: `/${f}`, crossorigin: "" },
          injectTo: "head" as const,
        }));
      },
    },
  };
}

// The app serves the license text of every package it is built from, in
// public/legal/third-party-web.txt. A package the build loads without a text there stops it.
function licenseTexts(): Plugin {
  return {
    name: "kb-license-texts",
    apply: "build",
    generateBundle() {
      const texts = readFileSync(
        new URL("./public/legal/third-party-web.txt", import.meta.url),
        "utf8",
      );
      const listed = new Set(Array.from(texts.matchAll(/^npm package: (\S+) /gm), (row) => row[1]));
      const missing = new Set<string>();
      for (const id of this.getModuleIds()) {
        const name = /.*\/node_modules\/((?:@[^/]+\/)?[^/]+)\//.exec(id)?.[1];
        if (name && !listed.has(name)) missing.add(name);
      }
      if (missing.size > 0) {
        this.error(
          `No license text for ${[...missing].sort().join(", ")}. Add each name to NPM_PACKAGES ` +
            `in deploy/dependency_notices.py and run "python deploy/dependency_notices.py write".`,
        );
      }
    },
  };
}

export default defineConfig({
  plugins: [
    installManifests(),
    licenseTexts(),
    preloadFonts(),
    paraglideVitePlugin({
      project: "./project.inlang",
      outdir: "./src/lib/paraglide",
      // The locale comes from the household setting later; English only in 1.0.
      strategy: ["baseLocale"],
    }),
    tailwindcss(),
    svelte(),
  ],
  build: {
    // Embedded into the Go binary by web/embed.go. dist/ itself holds a committed placeholder so
    // the Go build works before the first frontend build.
    outDir: "dist/app",
    emptyOutDir: true,
    assetsDir: "assets",
    // Fonts stay files: a tiny subset inlined as a data: URL is blocked by font-src 'self'.
    assetsInlineLimit: (file) => (/\.woff2?$/.test(file) ? false : undefined),
    rollupOptions: {
      // The service worker needs a fixed name at the root, so its scope is the whole
      // app; everything else keeps hashed names under assets/.
      // The jukebox page is its own small entry, served only at /jukebox/<key>.
      input: {
        index: "index.html",
        jukebox: "jukebox.html",
        reviewRenderer: "review-renderer.html",
        apiDocs: "docs/api.html",
        sw: "src/sw.ts",
      },
      output: {
        entryFileNames: (chunk) => (chunk.name === "sw" ? "sw.js" : "assets/[name]-[hash].js"),
      },
    },
  },
  server: {
    // Dev only: the Go server serves the built app in every real deployment.
    host: true,
    port: 5173,
    strictPort: true,
  },
  test: {
    include: ["src/**/*.test.ts"],
    environment: "node",
  },
});
