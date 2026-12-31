<script lang="ts">
  // The less common ways to add chapters, in one sheet: a web address, a stream,
  // audio from the household's own cards, audio kept in Your files, or a title from a
  // connected service. Files stay on the editor itself, as the usual way.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession } from "../builder-session.svelte";
  import Button from "./Button.svelte";
  import BuilderAddress from "./BuilderAddress.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    session,
    available,
    indexing,
    fetching = false,
    onrefused,
    onfetch,
    onreuse,
    onfiles,
    onservice,
    onclose,
  }: {
    session: BuilderSession;
    available: boolean;
    indexing: boolean;
    fetching?: boolean; // the server fetches a file the browser may not read
    onrefused: (names: string[]) => void;
    onfetch: (address: string) => void;
    onreuse: () => void;
    onfiles: () => void;
    onservice: () => void;
    onclose: () => void;
  } = $props();
  let sheet = $state<Sheet>();
  let next: "" | "reuse" | "files" | "service" = "";
  // The card picker, Your files or the service picker opens once this sheet has closed, so two are never stacked.
  function closed() {
    onclose();
    if (next === "reuse") onreuse();
    if (next === "files") onfiles();
    if (next === "service") onservice();
  }
</script>

<Sheet bind:this={sheet} title={m.builder_add_more()} onclose={closed}>
  <div class="ways">
    <BuilderAddress
      {session}
      {fetching}
      {onrefused}
      onfetch={(address) => {
        // The fetch shows on the draft itself, so this sheet gets out of its way.
        onfetch(address);
        sheet?.close();
      }}
    />
    <div class="way">
      <Button
        icon="stream"
        label={m.builder_add_stream()}
        onclick={() => {
          session.addStream();
          sheet?.close();
        }}
      />
      <p class="hint">{m.builder_add_stream_help()}</p>
    </div>
    <div class="way">
      <Button
        icon="library"
        label={indexing && !available ? m.builder_reuse_indexing() : m.builder_reuse()}
        disabled={!available}
        onclick={() => {
          next = "reuse";
          sheet?.close();
        }}
      />
      <p class="hint">{m.builder_reuse_help()}</p>
    </div>
    <div class="way">
      <Button
        icon="download"
        label={m.builder_add_kept()}
        onclick={() => {
          next = "files";
          sheet?.close();
        }}
      />
      <p class="hint">{m.builder_add_kept_help()}</p>
    </div>
    <div class="way">
      <Button
        icon="link"
        label={m.builder_add_service()}
        onclick={() => {
          next = "service";
          sheet?.close();
        }}
      />
      <p class="hint">{m.builder_add_service_help()}</p>
    </div>
  </div>
</Sheet>

<style>
  .ways {
    display: grid;
    gap: 1.25rem;
  }
  .way {
    display: grid;
    gap: 0.35rem;
    justify-items: start;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
