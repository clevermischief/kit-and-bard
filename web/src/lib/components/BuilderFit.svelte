<script lang="ts">
  // The parent looks over how a kept file would be cut, converted and, if they ask, played
  // faster, and hears a sample, before anything is made. The server lays the file
  // out; nothing here changes the file.
  import type { BuilderKeptPlan } from "../api/types.gen";
  import { BuilderError, duration } from "../builder";
  import { fits } from "../builder-copies.svelte";
  import { draftSeconds, type FitJob } from "../builder-fit.svelte";
  import type { BuilderSession } from "../builder-session.svelte";
  import { fitFailure } from "../builder-labels";
  import { bookTitles } from "../copy-layout";
  import { firstChoice, fitLayout, fitTitles, LENGTHS, OWN } from "../fit";
  import { speedText, TEMPOS, tempoToFit } from "../fit";
  import { getKeptPlan, madeTitle, sampleAddress } from "../kept-audio";
  import { m } from "../paraglide/messages.js";
  import { mediaSize } from "../studio-media";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let { job, session, onclose }: { job: FitJob; session: BuilderSession; onclose: () => void } =
    $props();
  const id = $props.id();
  let sheet = $state<ReturnType<typeof Sheet>>();
  // choice is how the chapters are cut: null until the file has been read once, then its
  // own chapters when it marks any, as long as fits, or so many minutes.
  let choice = $state<number | null>(null),
    tempo = $state(100);
  let plan = $state<BuilderKeptPlan | null>(null),
    error = $state(""),
    busy = $state(false),
    sample = $state(""),
    sampleFailed = $state(false);
  let turn = 0;

  const media = $derived(job.media?.id ?? 0);
  const minutes = $derived(choice ?? 0);
  const asked = $derived(fitLayout(minutes));
  const layout = $derived(asked.layout);

  // The server lays the file out again whenever the choice changes.
  $effect(() => {
    const mine = ++turn,
      shown = minutes;
    sample = "";
    sampleFailed = false;
    void getKeptPlan(media, asked.layout, asked.target, tempo).then(
      (got) => {
        if (mine !== turn) return;
        error = "";
        const first = choice === null;
        if (first) choice = firstChoice(got.chapters);
        // A file that marks its own chapters is laid out again by them before it is shown.
        if (!first || choice === shown) plan = got;
      },
      (e: unknown) => {
        if (mine === turn) error = e instanceof BuilderError ? e.code : "request_failed";
      },
    );
  });

  const count = $derived(plan?.pieces.length ?? 0);
  const total = $derived((plan?.pieces ?? []).reduce((sum, piece) => sum + piece.plays, 0));
  const longest = $derived(Math.max(0, ...(plan?.pieces ?? []).map((piece) => piece.plays)));
  const marked = $derived(plan?.chapters ?? 0);
  // What the rest of the draft plays for, so the card's own limit can be spoken of.
  const others = $derived(draftSeconds(session.rows, job.replaces));
  const room = $derived(session.limits.card_seconds - others);
  const over = $derived(plan !== null && total > room + 1);
  const quicker = $derived(plan && over ? tempoToFit(plan.seconds, room) : 0);
  const long = $derived((plan?.seconds ?? 0) > session.limits.track_seconds + 1);

  async function apply() {
    if (!plan || !job.media || busy) return;
    const titles =
      marked > 0
        ? bookTitles(plan.pieces, session.limits.title_max)
        : fitTitles(plan.name, count, session.limits.title_max, (name, n) =>
            m.builder_fit_part({ name, n }),
          );
    const title = madeTitle(
      plan,
      job.media.id,
      { layout, target: asked.target, loudnorm: session.loudnorm },
      titles,
    );
    if (!fits(title, session.rows.length - (job.replaces ? 1 : 0), session.limits)) {
      error = "fit_no_room";
      return;
    }
    busy = true;
    try {
      const at = session.rows.findIndex((row) => row.key === job.replaces);
      await session.addCopied(title);
      if (at >= 0) {
        // The new chapters take the place of the one that was too long.
        session.rows.splice(at + 1, 0, ...session.rows.splice(session.rows.length - count, count));
        session.remove(job.replaces);
      }
      sheet?.close();
    } catch (e) {
      error = e instanceof BuilderError ? e.code : "request_failed";
    } finally {
      busy = false;
    }
  }
</script>

<Sheet bind:this={sheet} title={m.builder_fit_title()} {onclose}>
  <div class="fit">
    {#if plan}
      <p class="file">
        <strong>{plan.name}</strong>
        <span>{duration(plan.seconds)} · {mediaSize(plan.bytes)}</span>
      </p>
      <p class="why">
        {long
          ? m.builder_fit_why_long({ minutes: Math.round(session.limits.track_seconds / 60) })
          : m.builder_fit_why_big({ mb: Math.floor(session.limits.upload_bytes / (1 << 20)) })}
        {m.builder_fit_unchanged()}
      </p>
      {#if marked > 0}<p class="why">{m.builder_fit_marks({ count: marked })}</p>{/if}
      <div class="field">
        <label for={id + "-length"}>{m.builder_fit_length()}</label>
        <select
          id={id + "-length"}
          value={minutes}
          disabled={busy}
          onchange={(event) => (choice = Number(event.currentTarget.value))}
        >
          {#if marked > 0 || minutes === OWN}
            <option value={OWN}>{m.builder_fit_length_own()}</option>
          {/if}
          {#each LENGTHS as option (option)}
            <option value={option}>
              {option === 0
                ? m.builder_fit_length_longest()
                : m.builder_fit_length_minutes({ minutes: option })}
            </option>
          {/each}
        </select>
      </div>
      <div class="field">
        <label for={id + "-speed"}>{m.builder_fit_speed()}</label>
        <select id={id + "-speed"} bind:value={tempo} disabled={busy}>
          {#each TEMPOS as option (option)}
            <option value={option}>
              {option === 100
                ? m.builder_fit_speed_recorded()
                : m.builder_fit_speed_times({ speed: speedText(option) })}
            </option>
          {/each}
        </select>
      </div>
      <p class="result" aria-live="polite">
        {#if count === 1}
          {m.builder_fit_result_one({ duration: duration(total) })}
        {:else if marked > 0}
          {m.builder_fit_result_own({
            count,
            total: duration(total),
            longest: duration(longest),
          })}
        {:else}
          {m.builder_fit_result({
            count,
            duration: duration(plan.pieces[0]?.plays ?? 0),
            total: duration(total),
          })}
        {/if}
      </p>
      {#if over}
        <Notice tone="warn">
          {m.builder_fit_card_over({
            hours: Math.round(session.limits.card_seconds / 3600),
            total: duration(total + others),
          })}
          {#if quicker > tempo}
            <Button
              variant="quiet"
              label={m.builder_fit_card_suggest({ speed: speedText(quicker) })}
              onclick={() => (tempo = quicker)}
            />
          {/if}
        </Notice>
      {/if}
      <div class="sample">
        {#if sample}
          <audio
            controls
            autoplay
            src={sample}
            aria-label={m.builder_fit_sample_label()}
            onerror={() => {
              sample = "";
              sampleFailed = true;
            }}
          ></audio>
        {:else}
          <Button
            variant="quiet"
            icon="play"
            label={m.builder_fit_sample()}
            onclick={() => {
              sampleFailed = false;
              sample = sampleAddress(media, Math.min(60, (plan?.seconds ?? 0) / 4), tempo);
            }}
          />
        {/if}
        {#if sampleFailed}<p class="hint">{m.builder_fit_sample_failed()}</p>{/if}
      </div>
    {:else if !error}
      <p class="hint" role="status">{m.builder_fit_reading({ name: job.name })}</p>
    {/if}
    {#if error}<Notice tone="error">{fitFailure(error, count)}</Notice>{/if}
  </div>
  {#snippet footer()}
    <div class="actions">
      <Button label={m.builder_cancel()} onclick={() => sheet?.close()} />
      <Button
        variant="primary"
        label={count === 1 ? m.builder_fit_apply_one() : m.builder_fit_apply({ count })}
        disabled={!plan || busy || count === 0}
        onclick={() => void apply()}
      />
    </div>
  {/snippet}
</Sheet>

<style>
  .fit {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.8rem;
  }
  .file {
    display: grid;
    gap: 0.15rem;
    overflow-wrap: anywhere;
  }
  .file span,
  .why,
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .field {
    display: grid;
    gap: 0.25rem;
  }
  .field label,
  .result {
    font-weight: 600;
  }
  .sample {
    display: grid;
    gap: 0.3rem;
    justify-items: start;
  }
  audio {
    width: 100%;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0.5rem;
  }
</style>
