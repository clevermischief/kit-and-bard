<script lang="ts">
  // A list of changes for the parent to look over before any is made: each has a
  // tick, all ticked to start with, and nothing changes until the button is pressed.
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Sheet from "./Sheet.svelte";

  export interface Change {
    where: string; // "Chapter 3", or the chapter's title
    before: string;
    after: string;
  }

  let {
    title,
    intro,
    changes,
    apply,
    onapply,
    onclose,
  }: {
    title: string;
    intro: string;
    changes: Change[];
    apply: (count: number) => string; // the button's words for that many changes
    onapply: (chosen: number[]) => void; // the places in changes that stay ticked
    onclose: () => void;
  } = $props();
  let sheet = $state<ReturnType<typeof Sheet>>();
  let skipped = $state<number[]>([]);
  const chosen = $derived(changes.map((_, i) => i).filter((i) => !skipped.includes(i)));

  function toggle(i: number, on: boolean) {
    skipped = on ? skipped.filter((s) => s !== i) : [...skipped, i];
  }
</script>

<Sheet bind:this={sheet} {title} {onclose}>
  <p class="intro">{intro}</p>
  <ul class="changes">
    {#each changes as change, i (i)}
      <li>
        <label>
          <input
            type="checkbox"
            checked={!skipped.includes(i)}
            onchange={(e) => toggle(i, e.currentTarget.checked)}
          />
          <span class="copy">
            <span class="where">{change.where}</span>
            <span class="before">
              <span class="sr-only">{m.builder_change_from()}</span>
              {change.before}
            </span>
            <span class="after">
              <span class="sr-only">{m.builder_change_to()}</span>
              {change.after}
            </span>
          </span>
        </label>
      </li>
    {/each}
  </ul>
  {#snippet footer()}
    <div class="actions">
      <Button label={m.builder_cancel()} onclick={() => sheet?.close()} />
      <Button
        variant="primary"
        label={apply(chosen.length)}
        disabled={chosen.length === 0}
        onclick={() => {
          onapply(chosen);
          sheet?.close();
        }}
      />
    </div>
  {/snippet}
</Sheet>

<style>
  .intro {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .changes {
    display: grid;
    gap: 0.25rem;
    margin: 0.75rem 0 0;
    padding: 0;
    list-style: none;
  }
  label {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: start;
    gap: 0.6rem;
    min-height: var(--hit-target);
    padding: 0.4rem 0.25rem;
    border-bottom: 1px solid var(--border-subtle);
  }
  input {
    margin-top: 0.2rem;
  }
  .copy {
    display: grid;
    gap: 0.1rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .where {
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .before {
    color: var(--text-secondary);
    text-decoration: line-through;
  }
  .after {
    font-weight: 600;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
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
