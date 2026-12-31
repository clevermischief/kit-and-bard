<script lang="ts">
  // What a parent sees once a new card is in the account. The card cannot be played
  // yet: it has to be linked to a blank card, which is the step parents most often report
  // failing. So the screen says that first and walks through it.
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";
  import LinkSteps from "./LinkSteps.svelte";

  let { titles, ondone, onnew }: { titles: string[]; ondone: () => void; onnew: () => void } =
    $props();
  const id = $props.id();
  const several = $derived(titles.length > 1);
</script>

<section class="finish" aria-labelledby={id}>
  <h3 {id}>
    <span class="tick" aria-hidden="true"><Icon name="check" /></span>
    <span>
      {several
        ? m.studio_finish_heading_many({ count: titles.length })
        : m.studio_finish_heading({ title: titles[0] ?? "" })}
    </span>
  </h3>
  {#if several}
    <ul class="titles">
      {#each titles as title, i (i)}<li>{title}</li>{/each}
    </ul>
  {/if}
  <p>{several ? m.studio_finish_next_many() : m.studio_finish_next()}</p>
  <LinkSteps {several} />
  <div class="actions">
    <Button variant="primary" label={m.studio_finish_done()} onclick={ondone} />
    <Button label={m.studio_finish_another()} onclick={onnew} />
  </div>
</section>

<style>
  .finish {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  h3 {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    font-family: var(--font-heading);
    font-size: 1.2rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .tick {
    display: grid;
    place-items: center;
    flex: none;
    width: 2rem;
    height: 2rem;
    border-radius: 50%;
    background: var(--status-ok);
    color: var(--bg-surface);
  }
  .titles {
    margin: 0;
    padding-left: 1.2rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
