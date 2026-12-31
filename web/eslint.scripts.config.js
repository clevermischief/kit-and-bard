// Lint Node scripts and browser callbacks in the pinned Node container.
// It lives here because this is where the pinned ESLint is installed. Scripts run in Node, and
// functions passed to a page run in a browser, so both sets of globals are known.
import js from "@eslint/js";
import globals from "globals";

export default [
  js.configs.recommended,
  {
    files: ["**/*.cjs"],
    languageOptions: { sourceType: "commonjs" },
  },
  {
    languageOptions: { globals: { ...globals.node, ...globals.browser } },
    linterOptions: { reportUnusedDisableDirectives: "error" },
  },
];
