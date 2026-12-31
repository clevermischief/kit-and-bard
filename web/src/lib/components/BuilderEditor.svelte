<script lang="ts">
  // One MYO draft: the card title, then its audio, one chapter per file or stream, so
  // adding audio is on the first screen of a phone. The description, cover and
  // loudness choice follow, then the plan over one or more cards and every problem the
  // server reports. Changes save by themselves; the add button works only once the draft is
  // saved, sent and has no problem.
  import { m } from "../paraglide/messages.js";
  import { BuilderError, deleteDraft, publishDraft } from "../builder";
  import { offerListen } from "../builder-listen.svelte";
  import type { BuilderSession } from "../builder-session.svelte";
  import { errorLabel } from "../builder-labels";
  import { go } from "../navigation";
  import Button from "./Button.svelte";
  import Sheet from "./Sheet.svelte";
  import Notice from "./Notice.svelte";
  import BuilderAbout from "./BuilderAbout.svelte";
  import BuilderAutoAdd from "./BuilderAutoAdd.svelte";
  import BuilderItemsSection from "./BuilderItemsSection.svelte";
  import BuilderPlan from "./BuilderPlan.svelte";

  // onclose leaves the editor, with a message or with the titles of new cards now in the
  // account. onreopen opens the draft again as the server has it: it changed there.
  let {
    session,
    studioLinked = true,
    fitting = false,
    fetching = false,
    onclose,
    onreopen,
  }: {
    session: BuilderSession;
    studioLinked?: boolean;
    fitting?: boolean; // the server can cut a file too long or too big for a track
    fetching?: boolean; // the server can fetch a file from a web address
    onclose: (message?: string, made?: string[], syncFailed?: boolean) => void;
    onreopen: () => void;
  } = $props();
  let adding = $state(false); // the server is adding the card by itself
  // One Listen for every chapter and track.
  offerListen({
    get editing() {
      return session.editing;
    },
    chapterOf: (key) => session.chapterOf(key),
  });
  let busy = $state(false),
    review = $state(0),
    confirmDelete = $state(false),
    confirmUpdate = $state(false);
  let error = $state(""),
    made = $state("");
  const id = $props.id();
  const madeBefore = $derived((session.view?.plan ?? []).some((p) => p.card_id !== ""));
  const parts = $derived(session.view?.plan.length ?? 0);
  const editing = $derived(session.editing !== "");
  const problems = $derived(session.view?.problems.length ?? 0);
  // What the bar at the bottom says: the one thing a parent needs to know before adding.
  const copying = $derived(session.copying);
  const copyUnderWay = $derived(copying.done + copying.failed < copying.total);
  const dockStatus = $derived(
    made
      ? ""
      : adding
        ? m.builder_auto_adding()
        : session.ready
          ? m.builder_ready()
          : copyUnderWay
            ? m.builder_copy_progress({ n: copying.done + 1, total: copying.total })
            : session.uploading
              ? m.builder_waiting_uploads()
              : session.details.busy
                ? m.builder_cover_service_busy()
                : problems > 0
                  ? problems === 1
                    ? m.builder_dock_problem_one()
                    : m.builder_dock_problems({ count: problems })
                  : session.saveError
                    ? m.builder_save_failed()
                    : "",
  );
  const makeLabel = $derived(
    editing || madeBefore
      ? m.builder_update()
      : parts > 1
        ? m.builder_make_many({ count: parts })
        : m.builder_make(),
  );

  // Save before showing the planned titles. Confirm only the revision the parent saw.
  async function confirmed(confirmedRevision: number) {
    if (!confirmedRevision) await session.flush();
    if (session.saveError) {
      if (session.saveError !== "draft_storage_full") error = session.saveError;
      return false;
    }
    if (!session.ready) return false;
    if (!editing && !session.autoAdd && confirmedRevision !== session.revision) {
      review = session.revision;
      return false;
    }
    return true;
  }

  // make adds the card(s) to the account, or updates the edited card. Once everything is in
  // the account the draft is gone, so the editor closes with the result.
  async function make(confirmedRevision = 0) {
    if (busy) return;
    busy = true;
    error = "";
    made = "";
    confirmUpdate = false;
    review = 0;
    try {
      if (!(await confirmed(confirmedRevision))) return;
      const result = await publishDraft(session.id, session.revision);
      const titles = result.cards.map((c) => c.title).join(", ");
      const message = editing ? m.builder_updated({ title: titles }) : m.builder_made({ titles });
      if (result.finished) {
        // A new card still has to be linked: the next screen walks through it.
        if (editing) onclose(message);
        else
          onclose(
            "",
            result.cards.map((c) => c.title),
            result.library_sync_failed,
          );
        return;
      }
      session.id = result.draft.id;
      session.revision = result.draft.revision;
      session.view = result.draft;
      made = message;
    } catch (e) {
      error = e instanceof BuilderError ? e.code : "request_failed";
      if (e instanceof BuilderError && e.problems.length && session.view)
        session.view.problems = e.problems;
    } finally {
      busy = false;
    }
  }

  async function remove() {
    busy = true;
    error = "";
    try {
      await session.flush();
      if (session.id !== 0) await deleteDraft(session.id, session.revision);
      onclose();
    } catch (e) {
      error = e instanceof BuilderError ? e.code : "request_failed";
      confirmDelete = false;
    } finally {
      busy = false;
    }
  }
</script>

<div class="editor" aria-labelledby={id + "-title"} role="group">
  <div class="top">
    <Button variant="quiet" icon="previous" label={m.builder_back()} onclick={() => onclose()} />
    <span class="saved" role="status">
      {session.saveError ? m.builder_save_failed() : session.id ? m.builder_saved() : ""}
    </span>
  </div>
  <h3 id={id + "-title"} class:sr-only={!editing}>
    {editing ? m.builder_editing_heading() : m.builder_editor_heading()}
  </h3>
  {#if editing}<p class="hint">{m.builder_editing_note()}</p>{/if}

  <label class="field">
    <span>{m.builder_card_title()}</span>
    <input
      type="text"
      bind:value={session.title}
      oninput={() => session.changed()}
      maxlength={session.limits.title_max}
      autocomplete="off"
    />
  </label>
  <BuilderItemsSection {session} {editing} {fitting} {fetching} headingId={id + "-items"} />

  <BuilderAbout {session} {editing} />

  {#if session.view}<BuilderPlan view={session.view} limits={session.limits} />{/if}

  {#if !editing}<BuilderAutoAdd {session} bind:adding onadded={() => onclose()} {onreopen} />{/if}
  {#if session.saveError === "draft_storage_full"}
    <Notice tone="error">{errorLabel(session.saveError)}</Notice>
    <Button
      variant="quiet"
      label={m.builder_retry()}
      disabled={busy}
      onclick={() => void session.flush()}
    />
  {/if}
  {#if session.saveError === "draft_changed" && !adding}<Notice tone="error">
      {m.builder_error_changed()}
    </Notice>{/if}
  {#if error}<Notice tone="error">
      <span>{errorLabel(error)}</span>
      {#if error === "studio_sign_in_required"}<Button
          variant="quiet"
          label={m.studio_signin_action()}
          onclick={() => go("/settings/account")}
        />{/if}
    </Notice>{/if}
  {#if made}<Notice tone="ok">{made}</Notice>{/if}
  {#if !studioLinked}<Notice>
      <span>{m.studio_editor_signin_notice()}</span>
      <Button
        variant="quiet"
        label={m.studio_signin_action()}
        onclick={() => go("/settings/account")}
      />
    </Notice>{/if}
  {#if review && session.view}
    <Sheet title={m.builder_review_add()} onclose={() => (review = 0)}>
      <ul class="break-words">
        {#each session.view.plan as part (part.number)}
          <li>{part.title}</li>
        {/each}
      </ul>
      {#snippet footer()}
        <Button variant="quiet" label={m.builder_cancel()} onclick={() => (review = 0)} />
        <Button
          variant="primary"
          label={makeLabel}
          disabled={!session.ready || busy || adding}
          onclick={() => void make(review)}
        />
      {/snippet}
    </Sheet>
  {/if}
  {#if confirmUpdate}<p class="hint">{m.builder_update_note()}</p>{/if}
  <!-- Always in reach while scrolling a long draft: what is left, and the add button. -->
  <div class="dock">
    <p class="dock-status" class:ready={session.ready && !made} role="status">{dockStatus}</p>
    {#if editing && confirmUpdate}
      <Button variant="quiet" label={m.builder_cancel()} onclick={() => (confirmUpdate = false)} />
      <Button
        variant="primary"
        label={m.builder_update_confirm()}
        pending={busy}
        disabled={!session.ready}
        onclick={() => void make()}
      />
    {:else}
      <Button
        variant="primary"
        label={makeLabel}
        pending={busy}
        disabled={!session.ready || adding}
        onclick={() => {
          if (editing) confirmUpdate = true;
          else void make();
        }}
      />
    {/if}
  </div>
  <div class="actions">
    {#if confirmDelete}<Button
        variant="danger"
        label={editing ? m.builder_discard_confirm() : m.builder_delete_confirm()}
        pending={busy}
        onclick={() => void remove()}
      />
    {:else}<Button
        variant="danger"
        label={editing ? m.builder_discard() : m.builder_delete()}
        disabled={busy}
        onclick={() => (confirmDelete = true)}
      />{/if}
  </div>
  {#if confirmDelete}<p class="hint">
      {editing ? m.builder_discard_note() : m.builder_delete_note()}
    </p>{/if}
</div>

<style>
  .editor {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .saved {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .field {
    display: grid;
    gap: 0.35rem;
    font-weight: 600;
    font-size: 0.9rem;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.2rem;
    font-weight: 700;
  }
  input[type="text"] {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 400;
  }
  .dock {
    position: sticky;
    bottom: 0;
    z-index: 2;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem 0.75rem;
    margin-inline: -1rem;
    padding: 0.75rem 1rem;
    border-top: 1px solid var(--border-subtle);
    background: var(--bg-surface);
    box-shadow: 0 -6px 12px -10px var(--illustration-shadow);
  }
  .dock-status {
    flex: 1 1 10rem;
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .dock-status.ready {
    color: var(--status-ok);
    font-weight: 600;
  }
  @media (max-width: 639px) {
    .dock {
      bottom: calc(var(--bottom-nav-height) + env(safe-area-inset-bottom));
    }
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }
</style>
