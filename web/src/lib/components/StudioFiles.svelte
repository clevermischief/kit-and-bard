<script lang="ts">
  import { go } from "../navigation";
  // Your files: the working files Studio kept on this server: audio added to cards,
  // pictures pulled into Pixel Lab and the pictures behind own covers. Browsing shows and
  // plays them, opens a picture in Pixel Lab and deletes; picking hands one back to use.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { StudioMediaItem, StudioMediaList } from "../api/types.gen";
  import { BuilderError } from "../builder";
  import { deleteMedia, getMedia, mediaSize, type MediaKind } from "../studio-media";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  type Mode = "browse" | "audio" | "picture";
  let {
    mode = "browse",
    onpick,
    onclose,
  }: { mode?: Mode; onpick?: (item: StudioMediaItem) => void; onclose: () => void } = $props();
  let sheet = $state<Sheet>();
  let list = $state<StudioMediaList | null>(null),
    failed = $state(""),
    kind = $state<MediaKind | "all">("all"),
    confirm = $state(0),
    busy = $state(0);
  const allowed = $derived(
    mode === "audio"
      ? ["audio"]
      : mode === "picture"
        ? ["picture", "cover"]
        : ["audio", "picture", "cover"],
  );
  const shown = $derived(
    (list?.items ?? []).filter(
      (i) => allowed.includes(i.kind) && (kind === "all" || i.kind === kind),
    ),
  );
  const kindNames: Record<MediaKind | "all", () => string> = {
    all: m.icon_browser_all,
    audio: m.media_kind_audio,
    picture: m.media_kind_picture,
    cover: m.media_kind_cover,
  };
  const when = (ms: number) => new Date(ms).toLocaleDateString(undefined, { dateStyle: "medium" });

  async function load() {
    try {
      list = await getMedia();
    } catch (e) {
      failed = e instanceof BuilderError ? e.code : "request_failed";
    }
  }
  onMount(() => {
    void load();
  });

  async function remove(item: StudioMediaItem) {
    busy = item.id;
    try {
      await deleteMedia(item.id);
      confirm = 0;
      await load();
    } catch {
      failed = "request_failed";
    } finally {
      busy = 0;
    }
  }
  function pick(item: StudioMediaItem) {
    onpick?.(item);
    sheet?.close();
  }
</script>

<Sheet bind:this={sheet} title={m.media_title()} size="wide" {onclose}>
  <div class="files">
    {#if failed}<Notice tone="error">{m.media_failed()}</Notice>
    {:else if !list}<p class="hint" role="status">{m.builder_loading()}</p>
    {:else if !list.available}<Notice>{m.media_unavailable()}</Notice>
    {:else}
      <p class="hint">
        {list.limit_bytes
          ? m.media_usage_limit({
              used: mediaSize(list.used_bytes),
              limit: mediaSize(list.limit_bytes),
            })
          : m.media_usage({ used: mediaSize(list.used_bytes) })}
        {#if !list.enabled}<br />{m.media_off_hint()}{/if}
      </p>
      {#if allowed.length > 1}
        <div class="chips" role="group" aria-label={m.media_kinds()}>
          {#each ["all", ...allowed] as k (k)}
            <button
              type="button"
              aria-pressed={kind === k}
              onclick={() => (kind = k as MediaKind | "all")}
            >
              {kindNames[k as MediaKind | "all"]()}
            </button>
          {/each}
        </div>
      {/if}
      {#if shown.length === 0}<p class="hint">{m.media_empty()}</p>{/if}
      <ul>
        {#each shown as item (item.id)}
          <li>
            {#if item.kind === "audio"}<span class="thumb audio" aria-hidden="true">
                <Icon name="music" />
              </span>
            {:else}<img class="thumb" src={item.url} alt="" loading="lazy" />{/if}
            <div class="about">
              <strong>{item.name}</strong>
              <span class="meta">
                {kindNames[item.kind as MediaKind]()} · {mediaSize(item.bytes)} · {when(
                  item.used_at,
                )}
              </span>
              {#if mode === "browse" && item.kind === "audio"}<audio
                  controls
                  preload="none"
                  src={item.url}
                ></audio>{/if}
            </div>
            <div class="actions">
              {#if mode !== "browse"}
                <Button variant="primary" label={m.media_use()} onclick={() => pick(item)} />
              {:else}
                {#if item.kind !== "audio"}<Button
                    label={m.media_open_pixel()}
                    onclick={() => {
                      go(`/studio/pixel?start=picture&file=${item.id}`);
                    }}
                  />{/if}
                {#if confirm === item.id}<Button
                    variant="danger"
                    label={m.media_delete_confirm()}
                    pending={busy === item.id}
                    onclick={() => void remove(item)}
                  />
                {:else}<Button
                    variant="quiet"
                    icon="close"
                    label={m.media_delete()}
                    onclick={() => (confirm = item.id)}
                  />{/if}
              {/if}
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</Sheet>

<style>
  .files {
    display: grid;
    gap: 0.75rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .chips {
    display: flex;
    gap: 0.35rem;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .chips button {
    flex: none;
    min-height: var(--hit-target);
    padding: 0 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .chips button[aria-pressed="true"] {
    background: var(--accent-kit);
    border-color: var(--accent-kit);
    color: var(--text-on-accent);
  }
  ul {
    display: grid;
    gap: 0.5rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: grid;
    grid-template-columns: 3rem minmax(0, 1fr);
    gap: 0.4rem 0.75rem;
    align-items: center;
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .thumb {
    width: 3rem;
    height: 3rem;
    object-fit: cover;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
  }
  .audio {
    display: grid;
    place-items: center;
    color: var(--accent-kit);
    font-size: 1.4rem;
  }
  .about {
    display: grid;
    gap: 0.15rem;
    min-width: 0;
  }
  .about strong {
    overflow-wrap: anywhere;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  audio {
    width: 100%;
    height: 2.25rem;
    margin-top: 0.25rem;
  }
  .actions {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0.35rem;
  }
</style>
