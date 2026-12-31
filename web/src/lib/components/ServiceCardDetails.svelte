<script lang="ts">
  // "Fill in the card's details": the title, description and cover a connected title
  // can give the card, each with its own tick. One the service has not got says so, and one
  // the card already has says it will be replaced. The last button takes the ticked details
  // without adding the sound, for a card that has it already.
  import type { ServiceItem } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import type { DetailChoice } from "../service-details";
  import Button from "./Button.svelte";

  // description is the service's own, or null while it is being read.
  let {
    item,
    description,
    has,
    want = $bindable(),
    pending,
    ononly,
  }: {
    item: ServiceItem;
    description: string | null;
    has: DetailChoice;
    want: DetailChoice;
    pending: boolean;
    ononly: () => void;
  } = $props();
  const noDescription = $derived(description === ""),
    noCover = $derived(item.cover_url === "");
  const any = $derived(
    want.title || (want.description && !noDescription) || (want.cover && !noCover),
  );
</script>

<fieldset disabled={pending}>
  <legend>{m.services_details_title()}</legend>
  <label class="choice">
    <input type="checkbox" bind:checked={want.title} />
    <span class="copy">
      <span>{m.builder_card_title()}</span>{#if has.title}{@render note(
          m.services_details_replaces(),
        )}{/if}
    </span>
  </label>
  <label class="choice" class:off={noDescription}>
    <input
      type="checkbox"
      bind:checked={() => want.description && !noDescription, (on) => (want.description = on)}
      disabled={noDescription}
    />
    <span class="copy">
      <span>{m.builder_description()}</span>
      {#if noDescription}{@render note(m.services_details_none())}
      {:else if description === null}{@render note(m.services_details_reading())}
      {:else if has.description}{@render note(m.services_details_replaces())}{/if}
    </span>
  </label>
  <label class="choice" class:off={noCover}>
    <input
      type="checkbox"
      bind:checked={() => want.cover && !noCover, (on) => (want.cover = on)}
      disabled={noCover}
    />
    <span class="copy">
      <span>{m.builder_cover()}</span>
      {#if noCover}{@render note(m.services_details_none())}
      {:else}{#if has.cover}{@render note(m.services_details_replaces())}{/if}{@render note(
          m.services_details_cover_help(),
        )}{/if}
    </span>
  </label>
  <div>
    <Button
      variant="quiet"
      label={m.services_details_only()}
      disabled={!any || pending}
      onclick={ononly}
    />
  </div>
</fieldset>

{#snippet note(text: string)}<span class="meta">{text}</span>{/snippet}

<style>
  fieldset {
    display: grid;
    gap: 0.15rem;
    min-width: 0;
    border: 0;
    padding: 0;
    margin: 0;
  }
  legend {
    padding: 0;
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  .choice {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: var(--hit-target);
    padding-block: 0.25rem;
  }
  .choice input {
    flex: none;
    width: 1.2rem;
    height: 1.2rem;
    accent-color: var(--accent-kit);
  }
  .off {
    color: var(--text-secondary);
  }
  .copy {
    display: grid;
    gap: 0.1rem;
  }
  .meta {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
