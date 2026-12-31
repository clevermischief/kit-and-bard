<script lang="ts">
  // How the draft spreads over cards and what still stops it being made, both as the
  // server worked them out at the last save.
  import type { BuilderDraftView, BuilderLimits } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { duration } from "../builder";
  import { problemLabel } from "../builder-labels";

  let { view, limits }: { view: BuilderDraftView; limits: BuilderLimits } = $props();
  const id = $props.id();
</script>

{#if view.plan.length === 1 && view.plan[0]}
  <p class="plan">
    {view.plan[0].seconds > 0
      ? m.builder_plan_one({ duration: duration(view.plan[0].seconds) })
      : m.builder_plan_streams()}
  </p>
{:else if view.plan.length > 1}
  <div class="plan">
    <p>{m.builder_plan_many({ count: view.plan.length })}</p>
    <ol>
      {#each view.plan as part (part.number)}
        <li>
          {m.builder_plan_part({
            title: part.title,
            items: part.items,
            duration: duration(part.seconds),
          })}{#if part.card_id}
            · <span class="hint">{m.builder_plan_made()}</span>{/if}
        </li>
      {/each}
    </ol>
  </div>
{/if}
{#if view.problems.length}
  <section class="problems" aria-labelledby={id}>
    <h4 {id}>{m.builder_problems_heading()}</h4>
    <ul>
      {#each view.problems as problem, i (i)}<li>{problemLabel(problem, limits)}</li>{/each}
    </ul>
  </section>
{/if}

<style>
  .plan {
    display: grid;
    gap: 0.35rem;
    color: var(--text-primary);
    font-size: 0.9rem;
  }
  ol,
  ul {
    display: grid;
    gap: 0.2rem;
    margin: 0;
    padding-inline-start: 1.25rem;
  }
  .hint {
    color: var(--text-secondary);
  }
  .problems {
    display: grid;
    gap: 0.35rem;
    padding: 0.75rem;
    border: 1px solid var(--status-warn);
    border-radius: var(--radius-md);
    font-size: 0.9rem;
  }
  h4 {
    font-weight: 700;
  }
</style>
