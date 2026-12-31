// Only this documentation entry loads the self-hosted Swagger UI distribution.
import bundle from "swagger-ui-dist/swagger-ui-bundle.js?url";
import "swagger-ui-dist/swagger-ui.css";
import license from "swagger-ui-dist/LICENSE?raw";
import notices from "swagger-ui-dist/swagger-ui-bundle.js.LICENSE.txt?raw";

for (const [id, text] of [
  ["license", license],
  ["notices", notices],
] as const) {
  const notice = document.getElementById(id);
  if (notice) notice.textContent = text;
}

declare global {
  interface Window {
    SwaggerUIBundle(options: Record<string, unknown>): unknown;
  }
}

const script = document.createElement("script");
script.src = bundle;
script.onload = () => {
  window.SwaggerUIBundle({
    dom_id: "#reference",
    url: "/docs/herald-openapi.json",
    validatorUrl: null,
    supportedSubmitMethods: [],
    deepLinking: true,
    queryConfigEnabled: false,
    plugins: [
      () => ({ components: { authorizeBtn: () => null, authorizeOperationBtn: () => null } }),
    ],
  });
};
document.head.append(script);
