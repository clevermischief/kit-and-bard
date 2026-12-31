<script lang="ts">
  // Pixel Lab: draw a 16×16 icon, blank or from a copy of any icon the picker offers,
  // see it as a player shows it, and save it to the account's uploads or download it. Opened
  // with a draft, it shows the draft's chapters and Save and use puts the icon on one. A picture
  // can be shrunk into the drawing or traced under it, and a moving GIF can stay moving.
  // The drawing itself is kept on this server a moment after each change; the picture is not.
  import { onMount, untrack } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { BuilderDraftView, BuilderIconChoice, BuilderSavedIcon } from "../api/types.gen";
  import { BuilderError, getDraft } from "../builder";
  import { errorLabel } from "../builder-labels";
  import { iconName } from "../icon-picker";
  import { addressParam, go, here, withParam } from "../navigation";
  import { chapterImage, parseTarget, useIconOn, type CardTarget } from "../pixel-card";
  import { openMediaFile } from "../studio-media";
  import { DrawingKeeper } from "../pixel-drawings";
  import { PixelEditor } from "../pixel-editor";
  import { iconPixels } from "../pixel-lab";
  import { pictureFrom } from "../pixel-picture";
  import type { PictureChoice, Trace } from "../pixel-trace";
  import { PALETTE, loadRecent, saveRecent, withRecent } from "../pixel-palette";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import PageHeader from "./PageHeader.svelte";
  import PixelBoard from "./PixelBoard.svelte";
  import PixelCardStrip from "./PixelCardStrip.svelte";
  import PixelDrawings from "./PixelDrawings.svelte";
  import PixelKeepStatus from "./PixelKeepStatus.svelte";
  import PixelIconChooser from "./PixelIconChooser.svelte";
  import PixelMoving from "./PixelMoving.svelte";
  import PixelPictureSheet from "./PixelPictureSheet.svelte";
  import PixelPreview from "./PixelPreview.svelte";
  import PixelSave from "./PixelSave.svelte";
  import PixelStartSheet from "./PixelStartSheet.svelte";
  import PixelToolbar from "./PixelToolbar.svelte";
  import PixelTraceControls from "./PixelTraceControls.svelte";

  let version = $state(0),
    grid = $state(true),
    name = $state(""),
    recent = $state<string[]>(loadRecent());
  type Start = "blank" | "icon" | "picture";
  let choosing = $state(false),
    confirm = $state<Start | null>(null),
    note = $state(""),
    failed = $state(false);
  let picturing = $state<{ initial?: File | string | undefined } | null>(null),
    trace = $state<Trace>();
  let target = $state<CardTarget>(),
    view = $state<BuilderDraftView | null>(null),
    cardNote = $state(""),
    cardError = $state("");
  let listing = $state(false),
    starting = $state(false),
    keepVersion = $state(0),
    shown = $state("");
  let lastHex = "";
  let keeper: DrawingKeeper | undefined;
  const editor = new PixelEditor(changed);
  lastHex = editor.hex;
  keeper = new DrawingKeeper(editor, () => name, kept);
  const keep = keeper;

  // kept re-renders the status and puts the drawing's number in the address, so a reload or
  // another device opens it again.
  function kept() {
    keepVersion++;
    const hash = withParam(here(), "drawing", keep.id ? String(keep.id) : "");
    if (hash !== here() && here().startsWith("/studio/pixel"))
      history.replaceState(history.state, "", hash);
  }

  $effect(() => {
    void name;
    untrack(() => keep.changed());
  });

  // changed redraws, keeps the drawing, and remembers a colour not in the palette once chosen.
  function changed() {
    version++;
    keeper?.changed();
    const hex = editor.hex;
    if (hex !== lastHex && !PALETTE.includes(hex)) {
      recent = withRecent(recent, hex);
      saveRecent(recent);
    }
    lastHex = hex;
  }

  // start begins a new drawing once the current one is kept; one that cannot be kept is only
  // given up after asking.
  async function start(kind: Start, initial?: File | string) {
    await keep.flush();
    const atRisk = keep.unkept && (keep.state === "failed" || keep.state === "conflict");
    if (atRisk && confirm !== kind) {
      confirm = kind;
      return;
    }
    confirm = null;
    note = "";
    failed = false;
    if (kind === "icon") {
      choosing = true;
      return;
    }
    if (kind === "picture") {
      picturing = { initial };
      return;
    }
    begin(undefined, "");
  }

  // begin starts a new kept drawing from these pixels, or a blank one.
  function begin(px: Uint8ClampedArray | undefined, title: string, underlay?: Trace) {
    keep.start();
    editor.replace(px);
    name = title;
    trace = underlay;
    keep.changed();
  }

  // pictured starts from the picture sheet's choice: the shrunk picture, a blank board over it,
  // or a moving icon.
  function pictured(choice: PictureChoice) {
    if (!choice.moving) {
      begin(choice.blank ? undefined : choice.px, choice.name, choice.trace);
      return;
    }
    keep.start();
    editor.showMoving(choice.moving.icon, choice.moving.first);
    name = choice.name;
    trace = undefined;
    keep.changed();
  }

  // pasted opens the picture sheet with a picture or web address pasted anywhere but a text field.
  function pasted(event: ClipboardEvent) {
    if (
      picturing ||
      choosing ||
      listing ||
      event.target instanceof HTMLInputElement ||
      event.target instanceof HTMLTextAreaElement
    )
      return;
    const given = pictureFrom(event.clipboardData);
    if (!given) return;
    event.preventDefault();
    void start("picture", given);
  }

  async function copy(image: string, frames: number, title: string) {
    try {
      const start = await iconPixels(image, frames);
      await keep.flush();
      begin(start.px, title);
      note = start.changed ? m.pixel_copy_changed() : "";
    } catch {
      failed = true;
    }
  }
  const copyChoice = (icon: BuilderIconChoice) =>
    void copy(icon.image_url, icon.frames, iconName(icon));

  async function open(id: number) {
    await keep.flush();
    note = "";
    failed = false;
    confirm = null;
    trace = undefined;
    try {
      name = (await keep.open(id)).name;
    } catch (e) {
      keep.error = e instanceof BuilderError ? e.code : "request_failed";
      keepVersion++;
    }
  }

  // readTarget follows the address: a draft and chapter to work on, or none.
  async function readTarget() {
    target = parseTarget(
      addressParam(here(), "draft"),
      addressParam(here(), "chapter"),
      addressParam(here(), "track"),
    );
    cardError = "";
    cardNote = "";
    if (!target) {
      view = null;
      return;
    }
    try {
      view = await getDraft(target.draft);
    } catch (e) {
      view = null;
      cardError = e instanceof BuilderError ? e.code : "request_failed";
    }
  }

  function select(n: number) {
    if (!target) return;
    target = { draft: target.draft, chapter: n };
    cardNote = "";
    history.replaceState(
      history.state,
      "",
      withParam(withParam(here(), "chapter", String(n)), "track", ""),
    );
  }

  // used puts the saved icon on the chosen chapter and moves on to the next one.
  async function used(icon: BuilderSavedIcon) {
    if (!view || !target) return;
    const n = target.chapter,
      t = target.track ?? 0;
    try {
      view = await useIconOn(view, n, icon.ref, t);
      if (t) {
        cardNote = m.pixel_card_used_track({ n, track: t });
        return;
      } // a track's icon: stay on it
      if (n < view.draft.items.length) select(n + 1);
      cardNote = m.pixel_card_used({ n });
    } catch (e) {
      cardError = e instanceof BuilderError ? e.code : "request_failed";
    }
  }

  onMount(() => {
    void readTarget();
    const drawing = Number(addressParam(here(), "drawing"));
    if (Number.isSafeInteger(drawing) && drawing > 0) void open(drawing);
    // ?start=picture comes from Upload your own: the icon picker or Your icons.
    if (addressParam(here(), "start") === "picture") {
      const kept = Number(addressParam(here(), "file")); // a picture from Your files
      history.replaceState(
        history.state,
        "",
        withParam(withParam(here(), "start", ""), "file", ""),
      );
      void (Number.isSafeInteger(kept) && kept > 0
        ? openMediaFile(kept).then(
            (file) => start("picture", file),
            () => start("picture"),
          )
        : start("picture"));
    }
    const changedHash = () => void readTarget();
    window.addEventListener("popstate", changedHash);
    return () => {
      window.removeEventListener("popstate", changedHash);
      keep.close();
    };
  });

  const moving = $derived.by(() => {
    void version;
    return editor.moving;
  });
  const chosen = $derived(view && target ? view.draft.items[target.chapter - 1] : undefined);
  const chosenImage = $derived(
    view && target ? chapterImage(view, target.chapter, target.track) : "",
  );
  const cardLabel = (code: string) =>
    code === "chapter_gone"
      ? m.pixel_card_gone()
      : code === "request_failed"
        ? m.builder_load_failed()
        : errorLabel(code);

  function keys(event: KeyboardEvent) {
    const target = event.target;
    if (
      !(event.ctrlKey || event.metaKey) ||
      (target instanceof HTMLInputElement && target.type === "text")
    )
      return;
    const key = event.key.toLowerCase();
    if (key === "z" && !event.shiftKey) {
      event.preventDefault();
      editor.undo();
    } else if (key === "y" || (key === "z" && event.shiftKey)) {
      event.preventDefault();
      editor.redo();
    }
  }
</script>

<svelte:window onkeydown={keys} onpaste={pasted} />

<section aria-labelledby="pixel-heading" class="grid gap-4">
  {#if target}<div class="back">
      <Button
        variant="quiet"
        icon="previous"
        label={m.pixel_card_back()}
        onclick={() => go(`/studio?draft=${target?.draft ?? 0}`)}
      />
    </div>{/if}
  <PageHeader id="pixel-heading" title={m.pixel_heading()} intro={target ? "" : m.pixel_intro()}>
    {#snippet actions()}
      <Button icon="plus" label={m.pixel_new()} onclick={() => (starting = true)} />
      <Button icon="library" label={m.pixel_drawings()} onclick={() => (listing = true)} />
    {/snippet}
  </PageHeader>
  {#if confirm}
    <Notice tone="warn">
      {m.pixel_discard()}
      <Button
        variant="danger"
        label={m.pixel_discard_yes()}
        onclick={() => void start(confirm ?? "blank")}
      />
      <Button variant="quiet" label={m.pixel_discard_no()} onclick={() => (confirm = null)} />
    </Notice>
  {/if}
  {#if view && target}
    <PixelCardStrip {view} chapter={target.chapter} onselect={select} />
    {#if chosen?.web_icon}<Notice>{m.icon_picker_has_web()}</Notice>{/if}
    {#if chosenImage}<div>
        <Button
          variant="quiet"
          icon="pixel"
          label={m.pixel_card_copy({ n: target.chapter })}
          onclick={() => void copy(chosenImage, 1, chosen?.title ?? "")}
        />
      </div>{/if}
  {/if}
  {#if cardNote}<Notice tone="ok">{cardNote}</Notice>{/if}
  {#if cardError}<Notice tone="error">{cardLabel(cardError)}</Notice>{/if}
  {#if note}<Notice>{note}</Notice>{/if}
  {#if failed}<Notice tone="error">{m.pixel_copy_failed()}</Notice>{/if}
  <div class="lab">
    <div class="drawing">
      {#if moving}<PixelMoving {editor} icon={moving} onshown={(image) => (shown = image)} />
      {:else}
        <PixelBoard {editor} {version} {grid} {trace} />
        {#if trace}<PixelTraceControls bind:trace onremove={() => (trace = undefined)} />{/if}
      {/if}
      <PixelKeepStatus keeper={keep} version={keepVersion} onopen={(id) => void open(id)} />
    </div>
    <div class="side">
      {#if !moving}<PixelToolbar {editor} {version} {recent} bind:grid />{/if}
      <PixelPreview {editor} {version} image={moving ? shown : ""} />
      <PixelSave
        {editor}
        {version}
        bind:name
        saveLabel={view && target
          ? target.track
            ? m.pixel_save_use_track({ n: target.chapter, track: target.track })
            : m.pixel_save_use({ n: target.chapter })
          : undefined}
        onsaved={(icon) => void used(icon)}
      />
    </div>
  </div>
</section>
{#if picturing}<PixelPictureSheet
    initial={picturing.initial}
    onuse={pictured}
    onclose={() => (picturing = null)}
  />{/if}
{#if choosing}<PixelIconChooser onpick={copyChoice} onclose={() => (choosing = false)} />{/if}
{#if starting}<PixelStartSheet
    onstart={(kind) => void start(kind)}
    onclose={() => (starting = false)}
  />{/if}
{#if listing}<PixelDrawings
    current={keep.id}
    onopen={(id) => void open(id)}
    onclose={() => (listing = false)}
  />{/if}

<style>
  .back {
    margin-block-end: -0.75rem;
  }
  .lab {
    display: grid;
    gap: 1.25rem;
  }
  .drawing {
    display: grid;
    gap: 0.6rem;
    justify-items: center;
  }
  .side {
    display: grid;
    gap: 1.25rem;
    align-content: start;
  }
  @media (min-width: 900px) {
    .lab {
      grid-template-columns: minmax(0, 28rem) minmax(0, 1fr);
      align-items: start;
    }
  }
</style>
