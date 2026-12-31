<script lang="ts">
  import type { PlaySend, SourceTotal } from "../api/types.gen";
  import { playbackSourceLabel } from "../activity";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";

  let { sources, sends }: { sources: SourceTotal[]; sends: PlaySend[] } = $props();
  let limit = $state(25);
  const number = new Intl.NumberFormat(getLocale(), { maximumFractionDigits: 1 });
  const when = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });
</script>

{#if sources.length}
  <h4>{m.activity_sources()}</h4>
  <table>
    <thead>
      <tr>
        <th scope="col">{m.activity_source()}</th><th scope="col">{m.activity_sessions()}</th><th
          scope="col"
        >
          {m.history_minutes()}
        </th>
      </tr>
    </thead>
    <tbody>
      {#each sources as row (row.source)}
        <tr>
          <th scope="row">{playbackSourceLabel(row.source)}</th><td>
            {number.format(row.sessions)}
          </td><td>{number.format(row.milliseconds / 60000)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

{#if sends.length}
  <details>
    <summary>{m.activity_play_sends({ count: number.format(sends.length) })}</summary>
    <ol>
      {#each sends.slice(0, limit) as send, index (`${send.player_id}:${send.card_id}:${send.sent_at}:${index}`)}
        <li>
          <time datetime={new Date(send.sent_at).toISOString()}>{when.format(send.sent_at)}</time>
          <strong>{send.card_title || send.card_id}</strong>
          <span>{send.player_name}</span>
          <span>{send.matched ? m.activity_send_matched() : m.activity_send_unmatched()}</span>
        </li>
      {/each}
    </ol>
    {#if limit < sends.length}<button type="button" onclick={() => (limit += 25)}>
        {m.history_more()}
      </button>{/if}
  </details>
{/if}

<style>
  h4 {
    font-weight: 700;
  }
  table {
    border-collapse: collapse;
    margin-block: 0.5rem;
    width: 100%;
  }
  th,
  td {
    padding: 0.3rem;
    text-align: start;
  }
  td {
    font-variant-numeric: tabular-nums;
  }
  details {
    margin-block: 0.8rem;
  }
  summary {
    cursor: pointer;
  }
  ol {
    padding-inline-start: 1.4rem;
  }
  li {
    padding-block: 0.4rem;
  }
  li > * {
    display: block;
  }
  time,
  li span {
    color: var(--text-secondary);
  }
  button {
    min-height: var(--hit-target);
  }
</style>
