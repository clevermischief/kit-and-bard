// Checks for project rules that ESLint cannot see.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { STORAGE_KEY, THEMES } from "./theme";

const SRC = join(import.meta.dirname, "..");

function svelteFiles(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const p = join(dir, e.name);
    if (e.isDirectory()) return e.name === "paraglide" ? [] : svelteFiles(p);
    return e.name.endsWith(".svelte") ? [p] : [];
  });
}

describe("project guards", () => {
  it("has no literal colours in .svelte files", () => {
    const colour = /#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(/i;
    const offenders = svelteFiles(SRC).filter((f) => colour.test(readFileSync(f, "utf8")));
    expect(offenders).toEqual([]);
  });

  it("keeps the manual-dark and system-dark token blocks equal", () => {
    const css = readFileSync(join(SRC, "tokens.css"), "utf8");
    const block = (re: RegExp) => (css.match(re)?.[1] ?? "").replace(/\s+/g, " ").trim();
    const manual = block(/:root\[data-theme="dark"\]\s*\{([^}]*)\}/);
    const system = block(/:root:not\(\[data-theme\]\)\s*\{([^}]*)\}/);
    expect(manual).not.toBe("");
    expect(system).toBe(manual);
  });

  it("keeps the inline theme script in index.html in sync with theme.ts", () => {
    const html = readFileSync(join(SRC, "..", "index.html"), "utf8");
    const script = html.match(/<script id="kb-theme">(.*?)<\/script>/)?.[1] ?? "";
    expect(script).toContain(`"${STORAGE_KEY}"`);
    for (const t of THEMES.filter((t) => t !== "system")) {
      expect(script).toContain(`t==="${t}"`);
    }
  });

  it("softens brand illustrations with --art-brightness for Nursery Dim", () => {
    for (const name of ["EmptyState.svelte", "SetupWizard.svelte"]) {
      const source = readFileSync(join(SRC, "lib", "components", name), "utf8");
      expect(source).toContain("var(--art-brightness");
    }
  });
});
