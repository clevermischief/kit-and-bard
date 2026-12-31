<script lang="ts">
  // The tick that lets the server add a new card once its audio is ready, and what
  // the open page does while the server adds it. The server is the only one that adds: with
  // the tick on and nothing left to fix, this page waits and asks how the draft stands. A
  // draft that is gone was added; one that lost its tick was refused, and is opened again.
  import { m } from "../paraglide/messages.js";
  import { getDrafts } from "../builder-drafts";
  import { BuilderError, getDraft } from "../builder";
  import type { BuilderSession } from "../builder-session.svelte";
  import { errorLabel } from "../builder-labels";
  import Notice from "./Notice.svelte";

  const ASK_EVERY = 2500,
    ASK_AT_MOST = 24; // a minute; after that the parent can add the card by hand

  let {
    session,
    adding = $bindable(false),
    onadded,
    onreopen,
  }: {
    session: BuilderSession;
    adding?: boolean;
    onadded: () => void;
    onreopen: () => void;
  } = $props();

  // refused is why the server could not add the card, until the draft is saved again.
  const refused = $derived(session.view?.add_failed ?? "");
  // The server may be adding the card: the draft is ready, or the server wrote to it first.
  const due = $derived(
    session.autoAdd &&
      session.id !== 0 &&
      (session.ready ||
        session.saveError === "draft_changed" ||
        session.saveError === "draft_not_found"),
  );

  $effect(() => {
    if (!due) {
      adding = false;
      return;
    }
    const id = session.id;
    let stopped = false,
      gone = false,
      asked = 0,
      timer: ReturnType<typeof setTimeout> | undefined;
    const ask = async (): Promise<void> => {
      if (stopped) return;
      asked++;
      try {
        // The server removes the finished draft before the Library refresh returns.
        if (gone) {
          const list = await getDrafts();
          if (stopped) return;
          if (list.added.some((a) => a.draft === id)) return onadded();
        } else {
          const view = await getDraft(id);
          if (stopped) return;
          if (view.add_failed !== "" || view.draft.auto_add !== true) return onreopen();
        }
      } catch (e) {
        if (stopped) return;
        if (e instanceof BuilderError && e.code === "draft_not_found") gone = true;
      }
      if (gone && asked >= ASK_AT_MOST) return onadded();
      if (asked >= ASK_AT_MOST) adding = false;
      else timer = setTimeout(() => void ask(), ASK_EVERY);
    };
    adding = true;
    timer = setTimeout(() => void ask(), ASK_EVERY);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  });
</script>

{#if refused}<Notice tone="error">
    {m.builder_auto_add_failed({ reason: errorLabel(refused) })}
  </Notice>{/if}
<label>
  <input type="checkbox" bind:checked={session.autoAdd} onchange={() => session.changed()} />
  <span class="check-copy">
    <span>{m.builder_auto_add()}</span><span class="hint">{m.builder_auto_add_help()}</span>
  </span>
</label>

<style>
  label {
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
  }
  .check-copy {
    display: grid;
    gap: 0.15rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
