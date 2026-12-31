<script lang="ts">
  // Choosing an icon to edit a copy of in Pixel Lab: every icon the picker offers, with
  // the same browsing.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderIconChoice } from "../api/types.gen";
  import { getIcons } from "../icon-picker";
  import IconBrowser from "./IconBrowser.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let { onpick, onclose }: { onpick: (icon: BuilderIconChoice) => void; onclose: () => void } =
    $props();
  let sheet = $state<Sheet>();
  let icons = $state<BuilderIconChoice[] | null>(null),
    failed = $state(false);
  const shown = $derived(icons ? icons.filter((i) => i.image_url !== "") : []);

  onMount(() => {
    void (async () => {
      try {
        icons = (await getIcons()).icons;
      } catch {
        failed = true;
      }
    })();
  });

  function pick(icon: BuilderIconChoice) {
    onpick(icon);
    sheet?.close();
  }
</script>

<Sheet bind:this={sheet} title={m.pixel_from_icon_title()} size="wide" {onclose}>
  <div class="chooser">
    {#if failed}<Notice tone="error">{m.builder_error_unavailable()}</Notice>
    {:else if !icons}<p class="hint" role="status">{m.icon_picker_loading()}</p>
    {:else}<IconBrowser icons={shown} onpick={pick} />{/if}
  </div>
</Sheet>

<style>
  .chooser {
    display: grid;
    gap: 0.75rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
</style>
