<script lang="ts">
  // What a card says about itself: its description, its cover and the loudness choice. They
  // come after the chapters, so adding audio is on a phone's first screen.
  import { m } from "../paraglide/messages.js";
  import type { BuilderSession } from "../builder-session.svelte";
  import BuilderCoverField from "./BuilderCoverField.svelte";

  let { session, editing }: { session: BuilderSession; editing: boolean } = $props();
  const id = $props.id();
</script>

<section class="about" aria-labelledby={id}>
  <h4 {id}>{m.builder_details_heading()}</h4>
  <label class="field">
    <span>{m.builder_description()}</span>
    <textarea
      bind:value={session.description}
      oninput={() => session.changed()}
      rows="2"
      maxlength="4000"></textarea>
  </label>
  <BuilderCoverField {session} {editing} />
  <label>
    <input type="checkbox" bind:checked={session.loudnorm} onchange={() => session.changed()} />
    <span class="check-copy">
      <span>{m.builder_loudnorm()}</span><span class="hint">{m.builder_loudnorm_help()}</span>
    </span>
  </label>
</section>

<style>
  .about {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
  }
  h4 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .field {
    display: grid;
    gap: 0.35rem;
    font-weight: 600;
    font-size: 0.9rem;
  }
  textarea {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
    font-weight: 400;
    resize: vertical;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    font-weight: 400;
  }
  .check-copy {
    display: grid;
    gap: 0.1rem;
  }
</style>
