<script lang="ts">
  // The drawings kept on this server: open one to carry on, or delete it. Deleting a
  // drawing never touches an icon already saved to the account.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderDrawingSummary } from "../api/types.gen";
  import { BuilderError } from "../builder";
  import { errorLabel } from "../builder-labels";
  import { deleteDrawing, listDrawings } from "../pixel-drawings";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    current,
    onopen,
    onclose,
  }: { current: number; onopen: (id: number) => void; onclose: () => void } = $props();
  let sheet = $state<Sheet>();
  let drawings = $state<BuilderDrawingSummary[] | null>(null),
    failed = $state(""),
    confirm = $state(0),
    deleting = $state(0);

  async function load() {
    try {
      drawings = (await listDrawings()).drawings;
    } catch (e) {
      failed = e instanceof BuilderError ? e.code : "request_failed";
    }
  }
  onMount(() => {
    void load();
  });

  async function remove(d: BuilderDrawingSummary) {
    if (confirm !== d.id) {
      confirm = d.id;
      return;
    }
    deleting = d.id;
    failed = "";
    try {
      await deleteDrawing(d.id, d.revision);
      drawings = drawings?.filter((x) => x.id !== d.id) ?? null;
    } catch (e) {
      failed = e instanceof BuilderError ? e.code : "request_failed";
    } finally {
      deleting = 0;
      confirm = 0;
    }
  }

  function open(id: number) {
    onopen(id);
    sheet?.close();
  }
  const when = (ms: number) =>
    new Date(ms).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
  const label = (code: string) =>
    code === "drawing_changed"
      ? m.pixel_drawing_changed_elsewhere()
      : code === "request_failed"
        ? m.builder_load_failed()
        : errorLabel(code);
</script>

<Sheet bind:this={sheet} title={m.pixel_drawings_title()} {onclose}>
  <div class="drawings">
    <p class="hint">{m.pixel_drawings_where()}</p>
    {#if failed}<Notice tone="error">{label(failed)}</Notice>{/if}
    {#if !drawings && !failed}<p class="hint" role="status">{m.pixel_drawings_loading()}</p>
    {:else if drawings && drawings.length === 0}<p class="hint">{m.pixel_drawings_empty()}</p>
    {:else if drawings}
      <ul>
        {#each drawings as d (d.id)}
          <li class:current={d.id === current}>
            {#if d.preview}<img src={d.preview} alt="" width="40" height="40" />{:else}<span
                class="blank"
                aria-hidden="true"
              ></span>{/if}
            <span class="text">
              <strong>{d.name || m.pixel_drawing_unnamed()}</strong>
              <span class="meta">
                {d.kind === "moving"
                  ? m.pixel_drawing_moving({ when: when(d.updated_at) })
                  : when(d.updated_at)}
              </span>
            </span>
            <Button
              label={d.id === current ? m.pixel_drawing_open_current() : m.builder_open()}
              disabled={d.id === current}
              onclick={() => open(d.id)}
            />
            <Button
              variant={confirm === d.id ? "danger" : "quiet"}
              label={confirm === d.id ? m.pixel_drawing_delete_confirm() : m.pixel_drawing_delete()}
              pending={deleting === d.id}
              onclick={() => void remove(d)}
            />
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</Sheet>

<style>
  .drawings {
    display: grid;
    gap: 0.75rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  ul {
    display: grid;
    gap: 0.5rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  li.current {
    border-color: var(--accent-kit);
  }
  img,
  .blank {
    width: 40px;
    height: 40px;
    image-rendering: pixelated;
    border-radius: var(--radius-sm);
    background: var(--icon-screen);
  }
  .text {
    display: grid;
    flex: 1 1 8rem;
    min-width: 0;
  }
  strong {
    overflow-wrap: anywhere;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
</style>
