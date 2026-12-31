<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import generated from "../localization/report.generated.json";

  interface Actor {
    id: string;
    name: string;
    kind: string;
    provider?: string;
    model?: string;
    versionKind?: string;
  }
  interface Locale {
    locale: string;
    status: string;
    total: number;
    current: number;
    reviewed: number;
    aiEdited: number;
    aiReplaced: number;
    outdated: number;
    origins: Record<string, number>;
    actors: Actor[];
  }
  // This is checked repository-generated data, bundled with this release; no runtime service.
  const locales: Locale[] = generated.locales;
  const names = new Intl.DisplayNames([generated.sourceLocale], {
    type: "language",
    languageDisplay: "standard",
  });
  const number = new Intl.NumberFormat(generated.sourceLocale);
  const statuses: Record<string, () => string> = {
    source: m.language_status_source,
    planned: m.language_status_planned,
    beta: m.language_status_beta,
    reviewed: m.language_status_reviewed,
  };
</script>

<section class="panel" aria-labelledby="language-current">
  <h3 id="language-current">{m.language_current()}</h3>
  <p>{names.of(generated.sourceLocale)}</p>
  <p class="hint">{m.language_english_only()}</p>
</section>

<section class="panel" aria-labelledby="language-progress">
  <h3 id="language-progress">{m.language_progress()}</h3>
  <p class="hint">{m.language_progress_help()}</p>
  <div class="locales">
    {#each locales as locale (locale.locale)}
      <article aria-label={names.of(locale.locale)}>
        <div class="locale-heading">
          <h4>{names.of(locale.locale)}</h4>
          <span class="badge">{statuses[locale.status]?.() ?? locale.status}</span>
        </div>
        {#if locale.status === "planned"}
          <p class="hint">{m.language_planned_help()}</p>
        {:else}
          <dl>
            <div>
              <dt>{m.language_coverage()}</dt>
              <dd>
                {m.language_count({
                  count: number.format(locale.current),
                  total: number.format(locale.total),
                })}
              </dd>
            </div>
            {#if locale.status !== "source"}
              <div>
                <dt>{m.language_reviewed()}</dt>
                <dd>
                  {m.language_count({
                    count: number.format(locale.reviewed),
                    total: number.format(locale.total),
                  })}
                </dd>
              </div>
              <div>
                <dt>{m.language_outdated()}</dt>
                <dd>{number.format(locale.outdated)}</dd>
              </div>
              <div>
                <dt>{m.language_origin_human()}</dt>
                <dd>{number.format(locale.origins["human"] ?? 0)}</dd>
              </div>
              <div>
                <dt>{m.language_origin_ai()}</dt>
                <dd>{number.format(locale.origins["ai"] ?? 0)}</dd>
              </div>
              <div>
                <dt>{m.language_origin_machine()}</dt>
                <dd>{number.format(locale.origins["machine"] ?? 0)}</dd>
              </div>
              <div>
                <dt>{m.language_origin_unknown()}</dt>
                <dd>{number.format(locale.origins["unknown"] ?? 0)}</dd>
              </div>
              <div>
                <dt>{m.language_ai_edited()}</dt>
                <dd>{number.format(locale.aiEdited)}</dd>
              </div>
              <div>
                <dt>{m.language_ai_replaced()}</dt>
                <dd>{number.format(locale.aiReplaced)}</dd>
              </div>
            {/if}
          </dl>
        {/if}
        {#if locale.status === "beta"}<p class="hint">{m.language_beta_notice()}</p>{/if}
        {#if locale.actors.length > 0}
          <details>
            <summary>{m.language_credits()}</summary>
            <ul>
              {#each locale.actors as actor (actor.id)}
                <li>
                  {actor.name}{#if actor.model}
                    — {actor.provider}: {actor.model}{#if actor.versionKind !== "exact"}
                      ({m.language_model_version_uncertain()}){/if}{/if}
                </li>
              {/each}
            </ul>
          </details>
        {/if}
      </article>
    {/each}
  </div>
</section>

<section class="panel" aria-labelledby="language-help">
  <h3 id="language-help">{m.language_help()}</h3>
  <p>{m.language_private_help()}</p>
  <details>
    <summary>{m.language_how_review_works()}</summary>
    <ol>
      <li>{m.language_review_context()}</li>
      <li>{m.language_review_suggest()}</li>
      <li>{m.language_review_approve()}</li>
      <li>{m.language_review_release()}</li>
    </ol>
  </details>
</section>

<style>
  .panel {
    display: grid;
    gap: 0.8rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  h4 {
    font-weight: 650;
  }
  .hint,
  dt {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .locales {
    display: grid;
    gap: 0.75rem;
  }
  article {
    display: grid;
    gap: 0.6rem;
    padding: 0.8rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .locale-heading {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .badge {
    font-size: 0.8rem;
    font-weight: 650;
    color: var(--text-secondary);
  }
  dl {
    display: grid;
    gap: 0.4rem;
  }
  dl > div {
    display: flex;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  dd {
    font-variant-numeric: tabular-nums;
  }
  summary {
    cursor: pointer;
    min-height: var(--hit-target);
    display: list-item;
    padding-block: 0.5rem;
  }
  ol,
  ul {
    padding-inline-start: 1.4rem;
    display: grid;
    gap: 0.5rem;
  }
</style>
