<script lang="ts">
  import { go } from "../navigation";
  // The icon picker for one chapter or track: every icon Studio knows, browsed by
  // source, kind and order, folded and grouped by pixels, or a web icon's
  // address. Picking one kind never removes the other; the parent is reminded of it instead.
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderIconChoice, BuilderIconList } from "../api/types.gen";
  import type { BuilderSession, Row } from "../builder-session.svelte";
  import { getIcons } from "../icon-picker";
  import Button from "./Button.svelte";
  import IconBrowser from "./IconBrowser.svelte";
  import IconWebTab from "./IconWebTab.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  // track is set for one track of a chapter with several: only that track's icon
  // changes, so the all-chapters choice is left out; Pixel Lab opens on that track.
  let {
    session,
    row,
    n,
    track = 0,
    onclose,
  }: {
    session: BuilderSession;
    row: Row;
    n: number;
    track?: number;
    onclose: () => void;
  } = $props();
  let sheet = $state<Sheet>();
  let list = $state<BuilderIconList | null>(null),
    failed = $state(false),
    web = $state(false),
    all = $state(false);

  onMount(() => {
    web = Boolean(row.item.web_icon && !row.item.icon);
    getIcons().then(
      (l) => {
        list = l;
      },
      () => {
        failed = true;
      },
    );
  });

  // make saves the draft, then opens Pixel Lab on this chapter or track, at its picture
  // import for Upload your own. Leaving would stop an upload still being sent, so it waits.
  const uploading = $derived(
    session.rows
      .flatMap((r) => [r, ...r.tracks])
      .some(
        (r) => r.progress !== null || (r.file && !r.item.upload && !r.item.audio && !r.failure),
      ),
  );
  let leaving = $state(false);
  async function make(picture = false) {
    leaving = true;
    await session.flush();
    leaving = false;
    if (session.id > 0 && !session.saveError)
      go(
        `/studio/pixel?draft=${session.id}&chapter=${n}${track ? `&track=${track}` : ""}${picture ? "&start=picture" : ""}`,
      );
  }

  function pick(icon: BuilderIconChoice) {
    session.setIcon(row.key, icon.ref, icon.image_url, all);
    sheet?.close();
  }
  function none() {
    session.setIcon(row.key, undefined, "", all);
    sheet?.close();
  }
</script>

<Sheet
  bind:this={sheet}
  title={track ? m.icon_picker_track_title({ n, track }) : m.icon_picker_title({ n })}
  size="wide"
  {onclose}
>
  <div class="picker">
    <div class="upload">
      <Button
        icon="camera"
        label={uploading ? m.icon_picker_make_wait() : m.icon_picker_upload()}
        pending={leaving}
        disabled={uploading}
        onclick={() => void make(true)}
      />
      <Button
        variant={web ? "primary" : "secondary"}
        icon="stream"
        label={m.icon_picker_tab_web()}
        pressed={web}
        onclick={() => (web = !web)}
      />
    </div>
    {#if web}
      <IconWebTab {session} {row} {all} ondone={() => sheet?.close()} />
    {:else}
      {#if row.item.web_icon}
        <Notice>
          {m.icon_picker_has_web()}
          <Button
            variant="quiet"
            label={m.icon_picker_remove_web()}
            onclick={() => session.setWebIcon(row.key, undefined, null, all)}
          />
        </Notice>
      {/if}
      {#if failed}<Notice tone="error">{m.builder_error_unavailable()}</Notice>
      {:else if !list}<p class="hint" role="status">{m.icon_picker_loading()}</p>
      {:else}
        {#if list.images_read < list.images_total}<p class="hint" role="status">
            {m.icon_picker_sorting({ read: list.images_read, total: list.images_total })}
          </p>{/if}
        <IconBrowser icons={list.icons} selected={row.item.icon ?? ""} onpick={pick} />
      {/if}
    {/if}
  </div>
  {#snippet footer()}
    {#if !track}<label class="all">
        <input type="checkbox" bind:checked={all} />
        {m.icon_picker_all()}
      </label>{/if}
    {#if !web}<Button variant="quiet" label={m.icon_picker_none()} onclick={none} />{/if}
    <Button
      icon="pixel"
      label={uploading ? m.icon_picker_make_wait() : m.icon_picker_make()}
      pending={leaving}
      disabled={uploading}
      onclick={() => void make()}
    />
  {/snippet}
</Sheet>

<style>
  .picker {
    display: grid;
    gap: 0.75rem;
  }
  .upload {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .all {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  .all input {
    width: 1.2rem;
    height: 1.2rem;
    accent-color: var(--accent-kit);
  }
</style>
