// Enforce size and safety limits on web code.
import js from "@eslint/js";
import svelte from "eslint-plugin-svelte";
import globals from "globals";
import ts from "typescript-eslint";
import svelteConfig from "./svelte.config.js";

/** @type {import("eslint").Linter.RulesRecord} */
const sizeAndComplexity = {
  "max-lines-per-function": ["error", { max: 80, skipBlankLines: false, skipComments: false }],
  complexity: ["error", 15],
  "max-depth": ["error", 4],
  "max-params": ["error", 5],
  "@typescript-eslint/no-explicit-any": "error",
  "@typescript-eslint/ban-ts-comment": "error",
};

export default ts.config(
  { ignores: ["dist/", "node_modules/", "src/lib/paraglide/"] },
  js.configs.recommended,
  ...ts.configs.strict,
  ...svelte.configs.recommended,
  {
    languageOptions: { globals: { ...globals.browser } },
    rules: sizeAndComplexity,
  },
  {
    files: ["**/*.ts"],
    rules: { "max-lines": ["error", { max: 450, skipBlankLines: false, skipComments: false }] },
  },
  {
    files: ["**/*.svelte", "**/*.svelte.ts"],
    languageOptions: {
      parserOptions: { parser: ts.parser, extraFileExtensions: [".svelte"], svelteConfig },
    },
    // Allow up to 400 lines per component.
    rules: { "max-lines": ["error", { max: 400, skipBlankLines: false, skipComments: false }] },
  },
  {
    files: ["*.config.{js,ts}", "**/*.test.ts"],
    languageOptions: { globals: { ...globals.node } },
  },
  {
    // Match .golangci.yml's _test.go exemption: unit tests are exempt from function-length caps.
    files: ["**/*.test.ts"],
    rules: { "max-lines-per-function": "off" },
  },
  {
    // Generated contracts follow the rulebook's generated-code size exception.
    files: ["src/lib/api/types.gen.ts", "src/lib/card-scan/wasm-bytes.gen.ts"],
    rules: { "max-lines": "off" },
  },
);
