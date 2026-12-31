<script lang="ts">
  // Where files come in: the picker (several at once), dropping files or a zip, or
  // pasting copied files anywhere on the page. A drop outside the zone is ignored rather
  // than letting the browser open the file and leave the page.
  import { m } from "../paraglide/messages.js";

  let { onfiles }: { onfiles: (files: File[]) => Promise<void> } = $props();
  let over = $state(false),
    reading = $state(false);

  async function take(files: File[]) {
    if (files.length === 0 || reading) return;
    reading = true;
    try {
      await onfiles(files);
    } finally {
      reading = false;
    }
  }

  function pick(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const files = [...(input.files ?? [])];
    input.value = "";
    void take(files);
  }

  const hasFiles = (event: DragEvent): boolean =>
    event.dataTransfer?.types.includes("Files") ?? false;

  function drop(event: DragEvent) {
    event.preventDefault();
    over = false;
    void take([...(event.dataTransfer?.files ?? [])]);
  }

  function paste(event: ClipboardEvent) {
    const files = [...(event.clipboardData?.files ?? [])];
    if (files.length === 0) return; // ordinary text pastes into the field as usual
    event.preventDefault();
    void take(files);
  }
</script>

<svelte:window
  onpaste={paste}
  ondragover={(e) => {
    if (hasFiles(e)) e.preventDefault();
  }}
  ondrop={(e) => {
    if (hasFiles(e)) e.preventDefault();
  }}
/>

<div
  class="zone"
  class:over
  role="group"
  aria-label={m.builder_add_files()}
  ondragenter={(e) => {
    if (hasFiles(e)) over = true;
  }}
  ondragover={(e) => {
    if (hasFiles(e)) {
      e.preventDefault();
      over = true;
    }
  }}
  ondragleave={(e) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) over = false;
  }}
  ondrop={drop}
>
  <label class="file-button">
    <input
      type="file"
      accept="audio/*,.mp3,.m4a,.m4b,.aac,.wav,.ogg,.opus,.flac,.zip,application/zip"
      multiple
      onchange={pick}
      disabled={reading}
    />
    <span>{m.builder_add_files()}</span>
  </label>
  <!-- A phone cannot have files dropped on it: it gets a hint about what may be chosen. -->
  <span class="hint" role="status">
    {#if reading}{m.builder_drop_reading()}{:else}
      <span class="mouse">{m.builder_drop()}</span>
      <span class="touch">{m.builder_add_files_help()}</span>
    {/if}
  </span>
</div>

<style>
  .touch {
    display: none;
  }
  @media (hover: none) {
    .mouse {
      display: none;
    }
    .touch {
      display: inline;
    }
  }
  .zone {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
    padding: 1rem;
    border: 2px dashed var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .zone.over {
    border-color: var(--accent-kit);
    background: var(--bg-surface-raised);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .file-button {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: var(--hit-target);
    padding: 0.5rem 1rem;
    border: 1px solid var(--accent-kit);
    border-radius: var(--radius-md);
    background: var(--accent-kit);
    color: var(--text-on-accent);
    font-size: 0.9rem;
    font-weight: 600;
    cursor: pointer;
  }
  .file-button:focus-within {
    outline: 2px solid var(--focus-ring);
    outline-offset: 2px;
  }
  .file-button input {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
</style>
