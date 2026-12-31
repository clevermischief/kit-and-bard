<script lang="ts">
  import { go } from "../navigation";
  // Your icons opens on All. The catalogue tracks placements on the household's current cards.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderIconChoice, BuilderIconList } from "../api/types.gen";
  import { getIcons, iconName, type IconFilterSource } from "../icon-picker";
  import Button from "./Button.svelte";
  import IconBrowser from "./IconBrowser.svelte";
  import Notice from "./Notice.svelte";
  import PixelIcon from "./PixelIcon.svelte";
  import Sheet from "./Sheet.svelte";

  let { onclose }: { onclose: () => void } = $props();
  let list = $state<BuilderIconList | null>(null),
    failed = $state(false),
    chosen = $state<BuilderIconChoice | null>(null);
  let source = $state<IconFilterSource>("all");

  onMount(() => {
    getIcons().then(
      (l) => {
        list = l;
      },
      () => {
        failed = true;
      },
    );
  });
</script>

<Sheet title={m.icon_library_title()} size="wide" {onclose}>
  <div class="library">
    {#if chosen}
      <div class="chosen" aria-live="polite">
        {#if chosen.image_url}<PixelIcon src={chosen.image_url} size={64} />{/if}
        <div>
          <strong>{iconName(chosen) || m.icon_picker_tile_unnamed()}</strong>
          {#if chosen.added_at}<p class="hint">
              {m.icon_library_added({
                date: new Date(chosen.added_at).toLocaleDateString(undefined, {
                  dateStyle: "medium",
                }),
              })}
            </p>{/if}
          {#if chosen.uses.length === 0}<p class="hint">{m.icon_library_unused()}</p>
          {:else}<ul>
              {#each chosen.uses as use, i (i)}<li>{use.card_title} · {use.title}</li>{/each}
            </ul>{/if}
        </div>
      </div>
    {/if}
    {#if failed}<Notice tone="error">{m.builder_error_unavailable()}</Notice>
    {:else if !list}<p class="hint" role="status">{m.icon_picker_loading()}</p>
    {:else}
      <IconBrowser
        icons={list.icons}
        selected={chosen?.ref ?? ""}
        bind:source
        onpick={(icon) => (chosen = icon)}
      />
    {/if}
    <p class="hint">{m.icon_library_kept()}</p>
  </div>
  {#snippet footer()}
    <Button
      icon="pixel"
      label={m.studio_hub_draw()}
      onclick={() => {
        go("/studio/pixel");
      }}
    />
    <Button
      variant="primary"
      icon="camera"
      label={m.icon_library_upload()}
      onclick={() => {
        go("/studio/pixel?start=picture");
      }}
    />
  {/snippet}
</Sheet>

<style>
  .library {
    display: grid;
    gap: 0.75rem;
  }
  .chosen {
    display: flex;
    gap: 0.85rem;
    align-items: flex-start;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface-raised);
  }
  .chosen strong {
    font-family: var(--font-heading);
  }
  .chosen ul {
    margin: 0.25rem 0 0;
    padding-left: 1.1rem;
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
</style>
