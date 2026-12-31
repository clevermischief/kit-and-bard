import { vitePreprocess } from "@sveltejs/vite-plugin-svelte";

/** @type {import("@sveltejs/vite-plugin-svelte").SvelteConfig} */
export default {
  preprocess: vitePreprocess(),
  // Runes mode everywhere: `export let` and `$:` fail to compile.
  compilerOptions: { runes: true },
};
