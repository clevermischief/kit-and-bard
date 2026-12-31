<script lang="ts">
  // The Studio workspace: start a new MYO card or edit one of the household's
  // own cards, and the drafts in progress. Both open the same editor. What is open is
  // in the address, so the phone's Back closes it and stays inside Studio.
  import { onMount } from "svelte";
  import type { BuilderAdded, BuilderDraftList, BuilderLibraryCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { BuilderError, getDraft } from "../builder";
  import { getDrafts, sawAdded, unseenAdded } from "../builder-drafts";
  import { editCard } from "../builder-library";
  import { BuilderSession } from "../builder-session.svelte";
  import { errorLabel } from "../builder-labels";
  import { go, here } from "../navigation";
  import { leaveStudioView, openStudio, studioView, type StudioPanel } from "../studio-address";
  import PageHeader from "./PageHeader.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import BuilderEditor from "./BuilderEditor.svelte";
  import CardLibrary from "./CardLibrary.svelte";
  import LinkSteps from "./LinkSteps.svelte";
  import Sheet from "./Sheet.svelte";
  import StudioSyncRetry from "./StudioSyncRetry.svelte";
  import StudioFinish from "./StudioFinish.svelte";
  import StudioDrafts from "./StudioDrafts.svelte";
  import StudioHub from "./StudioHub.svelte";
  import StudioIcons from "./StudioIcons.svelte";
  import StudioFiles from "./StudioFiles.svelte";

  let { studioLinked = true }: { studioLinked?: boolean } = $props();
  let list = $state<BuilderDraftList | null>(null);
  let failed = $state(""),
    opening = $state(0),
    done = $state(""),
    editing = $state("");
  let panel = $state<StudioPanel | "">("");
  let syncFailed = $state(false);
  let finished = $state<string[]>([]), // new cards now in the account, until Done
    linkHelp = $state(false);
  let added = $state<BuilderAdded[]>([]); // cards the server added that this browser has not shown
  let session = $state<BuilderSession | null>(null);
  let mounted = true,
    turn = 0;

  async function load() {
    failed = "";
    try {
      const drafts = await getDrafts();
      if (!mounted) return;
      list = drafts;
      added = unseenAdded(drafts.added);
    } catch (e) {
      if (mounted) failed = e instanceof BuilderError ? e.code : "request_failed";
    }
  }

  // shut closes the editor and reads the list again.
  function shut() {
    session?.close();
    session = null;
    void load();
  }

  // show makes the page match its address: a draft, a panel or the first page. It runs once
  // the list is loaded, and at every Back, Forward and step of the page's own.
  async function show() {
    if (!list || !mounted) return;
    const want = studioView(here()),
      mine = ++turn;
    panel = want.kind === "panel" ? want.panel : "";
    if (want.kind !== "draft") {
      if (session) shut();
      return;
    }
    if (session?.id === want.id) return;
    session?.close();
    session = want.id === 0 ? new BuilderSession(list.limits, undefined, list.numerals) : null;
    if (want.id !== 0) await read(want.id, mine, list);
  }

  // read opens a saved draft, unless the address has moved on meanwhile.
  async function read(id: number, mine: number, drafts: BuilderDraftList) {
    opening = id;
    failed = "";
    try {
      const view = await getDraft(id);
      if (mine === turn && mounted)
        session = new BuilderSession(drafts.limits, view, drafts.numerals);
    } catch (e) {
      if (mine !== turn || !mounted) return;
      failed = e instanceof BuilderError ? e.code : "request_failed";
      leaveStudioView(); // a draft that is gone: back to the first page, which says so
    } finally {
      if (mine === turn) opening = 0;
    }
  }

  // A new card's address names its draft once it is saved, so a reload opens it again.
  $effect(() => {
    const id = session?.id ?? 0,
      at = studioView(here());
    if (id !== 0 && at.kind === "draft" && at.id === 0) openStudio({ kind: "draft", id }, true);
  });

  // edit opens a published card as a draft, or resumes the draft already editing it. The
  // draft takes the place of the list of cards, so Back goes to the first page.
  async function edit(card: BuilderLibraryCard) {
    if (!list) return;
    editing = card.id;
    failed = "";
    done = "";
    try {
      const view = await editCard(card.id);
      if (!mounted) return;
      session?.close();
      session = new BuilderSession(list.limits, view, list.numerals);
      openStudio({ kind: "draft", id: view.id }, studioView(here()).kind === "panel");
    } catch (e) {
      failed = e instanceof BuilderError ? e.code : "request_failed";
      leaveStudioView();
    } finally {
      editing = "";
    }
  }

  // close leaves the editor with what to say on the first page, or with the new cards the
  // finish screen is about. Leaving is a step back, so Back does not open the draft again.
  function close(message = "", made: string[] = [], failedSync = false) {
    syncFailed = failedSync;
    done = message;
    finished = made;
    if (studioView(here()).kind === "home") shut();
    else leaveStudioView();
  }

  // reopen reads the open draft again as the server has it: the server changed it.
  function reopen() {
    session?.close();
    session = null;
    void show();
  }

  onMount(() => {
    const shown = () => void show();
    window.addEventListener("popstate", shown);
    void load().then(show);
    return () => {
      mounted = false;
      window.removeEventListener("popstate", shown);
      session?.close();
    };
  });
</script>

<section aria-labelledby="studio-heading" class="grid gap-4">
  <PageHeader
    id="studio-heading"
    title={m.studio_heading()}
    badge={m.studio_preview_badge()}
    intro={session ? "" : m.studio_intro()}
  />
  {#if !studioLinked && !session}<Notice>
      <span>{m.studio_preview_signin_notice()}</span>
      <Button
        variant="quiet"
        label={m.studio_signin_action()}
        onclick={() => go("/settings/account")}
      />
    </Notice>{/if}
  {#if done && !session}<Notice tone="ok">{done}</Notice>{/if}
  {#if added.length && !session}<Notice tone="ok">
      <span>{m.studio_added_itself({ titles: added.flatMap((a) => a.titles).join(", ") })}</span>
      <Button variant="quiet" label={m.studio_link_how()} onclick={() => (linkHelp = true)} />
      <Button
        variant="quiet"
        label={m.studio_added_seen()}
        onclick={() => {
          sawAdded(added);
          added = [];
        }}
      />
    </Notice>{/if}
  {#if !session && added.some((a) => a.library_sync_failed)}<StudioSyncRetry />{/if}
  {#if failed}<Notice tone="error">
      {failed === "request_failed" ? m.builder_load_failed() : errorLabel(failed)}
    </Notice>{#if !list}<Button label={m.builder_retry()} onclick={() => void load().then(show)} />
    {/if}{/if}
  {#if session}
    {#key session}<BuilderEditor
        {session}
        {studioLinked}
        fitting={list?.fitting ?? false}
        fetching={list?.fetching ?? false}
        onclose={close}
        onreopen={reopen}
      />{/key}
  {:else if finished.length}
    {#if syncFailed}<StudioSyncRetry />{/if}
    <StudioFinish
      titles={finished}
      ondone={() => (finished = [])}
      onnew={() => {
        finished = [];
        openStudio({ kind: "draft", id: 0 });
      }}
    />
  {:else if list}
    {@const tiles = {
      editing: editing !== "",
      onnew: () => {
        done = "";
        openStudio({ kind: "draft", id: 0 });
      },
      onedit: () => {
        done = "";
        openStudio({ kind: "panel", panel: "cards" });
      },
      onicons: () => openStudio({ kind: "panel", panel: "icons" }),
      onfiles: () => openStudio({ kind: "panel", panel: "files" }),
    }}
    <!-- With drafts, what a parent was making comes before the other things Studio does. -->
    <StudioHub {...tiles} part={list.drafts.length ? "first" : "all"} />
    <StudioDrafts
      drafts={list.drafts}
      {opening}
      onopen={(id) => {
        done = "";
        openStudio({ kind: "draft", id });
      }}
    />
    {#if list.drafts.length}<StudioHub {...tiles} part="rest" />{/if}
  {:else if !failed}<p role="status" class="hint">{m.builder_loading()}</p>{/if}
  {#if linkHelp}
    <Sheet title={m.studio_link_heading()} onclose={() => (linkHelp = false)}>
      <LinkSteps several={added.flatMap((a) => a.titles).length > 1} />
    </Sheet>
  {/if}
  {#if panel === "icons"}<StudioIcons onclose={leaveStudioView} />{/if}
  {#if panel === "files"}<StudioFiles onclose={leaveStudioView} />{/if}
  {#if panel === "cards" && list}
    <CardLibrary
      limits={list.limits}
      mode="choose"
      onchoose={(c) => void edit(c)}
      onclose={leaveStudioView}
    />
  {/if}
</section>

<style>
  .hint {
    color: var(--text-secondary);
  }
</style>
