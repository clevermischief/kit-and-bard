<script lang="ts">
  // Two offers under the Chapters heading, each shown only when it would
  // change something: tidying titles that came from file names, and player labels that
  // follow the book's own chapter numbers. Each shows what it would change first.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession } from "../builder-session.svelte";
  import { rowLabelChanges, titleChanges } from "../builder-tidy";
  import BuilderChanges from "./BuilderChanges.svelte";
  import Button from "./Button.svelte";

  let { session }: { session: BuilderSession } = $props();
  const titles = $derived(titleChanges(session.rows, session.limits.title_max));
  const labels = $derived(rowLabelChanges(session));
  let showing = $state<"" | "titles" | "labels">("");

  const where = (chapter: number, track: number) =>
    track
      ? m.builder_tidy_where_track({ n: chapter, t: track })
      : m.builder_tidy_where_chapter({ n: chapter });

  // What the parent saw is what is done: the lists are taken as they stand before the first
  // change, because each change makes the page work them out again.
  function tidy(chosen: number[]) {
    const seen = [...titles];
    for (const i of chosen) {
      const change = seen[i];
      if (change) change.row.item.title = change.after;
    }
    session.changed();
  }
  function relabel(chosen: number[]) {
    const seen = [...labels];
    for (const i of chosen) {
      const change = seen[i];
      if (change) change.row.item.label = change.next;
    }
    session.changed();
  }
</script>

{#if titles.length || labels.length}
  <div class="offers">
    {#if titles.length}
      <Button
        variant="quiet"
        icon="sparkle"
        label={m.builder_tidy_titles()}
        onclick={() => (showing = "titles")}
      />
    {/if}
    {#if labels.length}
      <Button
        variant="quiet"
        icon="swap"
        label={m.builder_labels_match()}
        onclick={() => (showing = "labels")}
      />
    {/if}
  </div>
{/if}
{#if showing === "titles"}
  <BuilderChanges
    title={m.builder_tidy_titles()}
    intro={m.builder_tidy_intro()}
    changes={titles.map((c) => ({
      where: where(c.chapter, c.track),
      before: c.before,
      after: c.after,
    }))}
    apply={(count) => (count === 1 ? m.builder_tidy_apply_one() : m.builder_tidy_apply({ count }))}
    onapply={tidy}
    onclose={() => (showing = "")}
  />
{:else if showing === "labels"}
  <BuilderChanges
    title={m.builder_labels_match()}
    intro={m.builder_labels_intro()}
    changes={labels.map((c) => ({
      where: c.title || m.builder_tidy_where_chapter({ n: c.chapter }),
      before: c.now,
      after: c.next,
    }))}
    apply={(count) =>
      count === 1 ? m.builder_labels_apply_one() : m.builder_labels_apply({ count })}
    onapply={relabel}
    onclose={() => (showing = "")}
  />
{/if}

<style>
  .offers {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 0.5rem;
  }
</style>
