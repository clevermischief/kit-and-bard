import { readFile, mkdir, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { resolve, dirname } from "node:path";
import { loadProject } from "./project.mjs";
import { loadContext } from "./context.mjs";
import { report, markdown } from "./report.mjs";
import { fingerprint, requireThat, placeholders } from "./provenance.mjs";
import { glossaryMarkdown, glossarySource } from "./glossary.mjs";

const root = fileURLToPath(new URL("../../", import.meta.url));

async function output(path, content, write) {
  const destination = resolve(root, path);
  if (write) {
    await mkdir(dirname(destination), { recursive: true });
    await writeFile(destination, content, "utf8");
    return;
  }
  let current = "";
  try {
    current = await readFile(destination, "utf8");
  } catch (error) {
    if (error.code !== "ENOENT") throw error;
  }
  requireThat(
    current.replaceAll("\r\n", "\n") === content,
    `${path} is stale; run npm run l10n:generate through scripts/npm.sh`,
  );
}

async function main() {
  const [command = "check", messageID] = process.argv.slice(2);
  requireThat(
    ["check", "generate", "inspect"].includes(command),
    "Usage: cli.mjs check|generate|inspect <web.message_id|server.message_id>",
  );
  const project = await loadProject(root);
  const context = await loadContext(root, project);
  if (command === "inspect") {
    if (messageID?.startsWith("glossary.")) {
      const term = context.glossary.terms[messageID.slice("glossary.".length)];
      requireThat(term, "unknown glossary concept id");
      process.stdout.write(
        JSON.stringify(
          { id: messageID, sourceHash: fingerprint(glossarySource(term)), ...term },
          null,
          2,
        ) + "\n",
      );
      return;
    }
    requireThat(messageID in project.source, "unknown message id");
    const source = project.source[messageID];
    process.stdout.write(
      JSON.stringify(
        {
          id: messageID,
          sourceLocale: "en-US",
          source,
          sourceHash: fingerprint(source),
          placeholders: placeholders(source),
          context: context.context.messages[messageID] ?? null,
        },
        null,
        2,
      ) + "\n",
    );
    return;
  }
  const data = report(project, context);
  await output(
    "web/src/lib/localization/report.generated.json",
    JSON.stringify(data, null, 2) + "\n",
    command === "generate",
  );
  await output("docs/translation-progress.md", markdown(data), command === "generate");
  await output(
    "docs/glossary.md",
    glossaryMarkdown(context.glossary, project),
    command === "generate",
  );
  process.stdout.write(
    `Localization ${command}: ${Object.keys(project.source).length} source messages; ${project.locales.length} locales.\n`,
  );
}

main().catch((error) => {
  process.stderr.write(`${error.message}\n`);
  process.exitCode = 1;
});
