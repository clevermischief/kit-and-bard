<script lang="ts">
  import { dateTime } from "../time-format";
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import ActivitySourceReport from "./ActivitySourceReport.svelte";
  import { getSummary, exportHistory, reportCard } from "../history-report";
  import type { Summary, LibraryCard } from "../api/types.gen";

  const {
    query,
    oninspect,
  }: { query: string; oninspect: (card: LibraryCard, opener: HTMLElement | null) => void } =
    $props();
  let summary = $state<Summary | null>(null);
  let loading = $state(true);
  let failure = $state("");
  let exporting = $state(false);
  let exportFailure = $state("");
  const controller = new AbortController();
  let exportController: AbortController | null = null;
  const numbers = new Intl.NumberFormat(getLocale(), { maximumFractionDigits: 1 });
  const dates = dateTime({ dateStyle: "medium" });
  let maximum = $derived(Math.max(1, ...(summary?.days.map((day) => day.milliseconds) ?? [])));
  const minutes = (ms: number) => numbers.format(ms / 60000);
  const problem = (error: unknown) =>
    error instanceof Error && error.message === "history_report_too_large"
      ? m.history_report_too_large()
      : m.history_report_failed();

  async function download() {
    if (exportController) return;
    exporting = true;
    exportFailure = "";
    const current = new AbortController();
    exportController = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    try {
      const url = URL.createObjectURL(await exportHistory(query, current.signal));
      const link = document.createElement("a");
      link.href = url;
      link.download = "kit-and-bard-history.csv";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (error) {
      if (exportController === current) exportFailure = problem(error);
    } finally {
      clearTimeout(timeout);
      if (exportController === current) {
        exporting = false;
        exportController = null;
      }
    }
  }

  onMount(() => {
    const timeout = setTimeout(() => controller.abort(), 10000);
    void getSummary(query, controller.signal)
      .then((value) => {
        summary = value;
      })
      .catch((error) => {
        failure = problem(error);
      })
      .finally(() => {
        clearTimeout(timeout);
        loading = false;
      });
    return () => {
      clearTimeout(timeout);
      controller.abort();
      exportController?.abort();
      exportController = null;
    };
  });
</script>

<section aria-labelledby="history-summary-title" aria-busy={loading}>
  <div class="heading">
    <h3 id="history-summary-title">{m.history_summary()}</h3>
    <button onclick={download} disabled={exporting}>
      {exporting ? m.history_exporting() : m.history_export()}
    </button>
  </div>
  <p class="note">{m.history_summary_explanation()}</p>
  {#if loading}<p role="status">{m.history_loading()}</p>{/if}
  {#if failure}<p role="alert">{failure}</p>{/if}
  {#if exportFailure}<p role="alert">{exportFailure}</p>{/if}
  {#if summary}
    <ActivitySourceReport sources={summary.sources} sends={summary.play_sends} />
    <p class="total">{m.history_total_minutes({ minutes: minutes(summary.milliseconds) })}</p>
    <div class="columns">
      <div>
        <h4>{m.history_daily()}</h4>
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard users need to scroll long date ranges) -->
        <div class="daily" role="region" aria-label={m.history_daily()} tabindex="0">
          <table>
            <thead>
              <tr>
                <th scope="col">{m.history_date()}</th><th scope="col">{m.history_minutes()}</th>
              </tr>
            </thead><tbody>
              {#each summary.days as day (day.date)}
                <tr>
                  <th scope="row">
                    <time datetime={day.date}>
                      {dates.format(new Date(`${day.date}T12:00:00`))}
                    </time>
                  </th><td>
                    <span
                      class="bar"
                      aria-hidden="true"
                      style:width={`${(100 * day.milliseconds) / maximum}%`}
                    ></span><span class="value">{minutes(day.milliseconds)}</span>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
      <div>
        <h4>{m.history_most_played()}</h4>
        {#if summary.cards.length === 0}<p>{m.history_no_totals()}</p>{/if}
        <ol>
          {#each summary.cards as card (card.card_id)}<li>
              {#if card.inspectable}<button
                  class="card-link"
                  onclick={(event) => oninspect(reportCard(card), event.currentTarget)}
                >
                  {card.card_title || card.card_id}
                </button>{:else}<span>{card.card_title || card.card_id}</span>{/if}
              <span>{m.history_card_minutes({ minutes: minutes(card.milliseconds) })}</span>
            </li>{/each}
        </ol>
      </div>
    </div>
  {/if}
</section>

<style>
  section {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    padding: 1rem;
    margin-bottom: 1.5rem;
    background: var(--bg-surface);
  }
  .heading {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.75rem;
  }
  h3,
  h4 {
    font-weight: 700;
  }
  h3 {
    font-size: 1.2rem;
  }
  h4 {
    margin-block: 0.5rem;
  }
  .note,
  li > span:last-child {
    color: var(--text-secondary);
  }
  .note {
    margin-block: 0.75rem;
    max-width: 75ch;
  }
  .total {
    font-size: 1.2rem;
    margin-block: 0.75rem;
  }
  .columns {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 1.5rem;
  }
  .daily {
    max-height: 20rem;
    overflow: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    text-align: start;
  }
  th,
  td {
    padding: 0.4rem;
  }
  tbody th {
    font-weight: normal;
    width: 55%;
  }
  td {
    position: relative;
    text-align: end;
  }
  .bar {
    position: absolute;
    inset-inline-start: 0;
    inset-block: 15%;
    background: var(--bg-surface-raised);
  }
  .value {
    position: relative;
  }
  ol {
    padding-inline-start: 1.5rem;
  }
  li {
    padding-block: 0.3rem;
    overflow-wrap: anywhere;
  }
  li > span:last-child {
    display: block;
  }
  button {
    min-height: 44px;
    padding: 0.5rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  .card-link {
    padding: 0;
    border: none;
    color: var(--accent-kit);
    text-align: start;
    text-decoration: underline;
  }
  @media (max-width: 639px) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
