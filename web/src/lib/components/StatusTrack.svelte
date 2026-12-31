<script lang="ts">
  import type { Snippet } from "svelte";
  import type { Line } from "../status-tracks";
  import Icon, { type IconName } from "./Icon.svelte";
  import StatusMark from "./StatusMark.svelte";

  // One track of the Status page: a heading, then one plain line per link in the
  // chain. note replaces the lines when this track cannot be seen from here; footer adds a row.
  let {
    id,
    title,
    icon,
    lines,
    note = "",
    footer,
  }: {
    id: string;
    title: string;
    icon: IconName;
    lines: Line[];
    note?: string;
    footer?: Snippet | undefined;
  } = $props();
</script>

<section class="track" aria-labelledby={id}>
  <h3 {id}><Icon name={icon} size="1.15rem" /><span>{title}</span></h3>
  {#if note}<p class="note">{note}</p>
  {:else}
    <ul>
      {#each lines as item (item.key)}
        <li class:attention={item.state === "warn" || item.state === "error"}>
          <span class="label">{item.label}</span>
          <span class="value">
            {#if item.state !== "info"}<StatusMark kind={item.state} />{/if}<span>
              {item.value}
            </span>
          </span>
        </li>
      {/each}
    </ul>
  {/if}
  {#if footer}<div class="footer">{@render footer()}</div>{/if}
</section>

<style>
  .track {
    display: grid;
    gap: 0.5rem;
    align-content: start;
    padding: 0.8rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    font-family: var(--font-heading);
    font-weight: 650;
  }
  h3 :global(svg) {
    color: var(--text-secondary);
  }
  ul {
    display: grid;
  }
  /* The label grows, so a short value sits at the end of the row and a long one wraps below it. */
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.15rem 1rem;
    padding-block: 0.55rem;
    border-top: 1px solid var(--border-subtle);
  }
  .label {
    flex: 1 0 auto;
    color: var(--text-secondary);
  }
  .value {
    display: inline-flex;
    align-items: baseline;
    gap: 0.45rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  li .value :global(.mark) {
    align-self: center;
    width: 0.8rem;
    height: 0.8rem;
  }
  li .value :global(.mark.warn) {
    width: 0.9rem;
    height: 0.9rem;
  }
  .attention .value {
    font-weight: 600;
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .footer {
    padding-top: 0.55rem;
    border-top: 1px solid var(--border-subtle);
  }
</style>
