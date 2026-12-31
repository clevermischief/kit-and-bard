<script lang="ts">
  // Recording a chapter with this device's microphone. The parent starts and stops
  // it, hears it back and names it; only then does it leave this device. Where the server
  // makes MP3s the recording is saved to Your files first, so it is not lost if the
  // phone sleeps, and the server makes the chapter from it. Elsewhere it goes on as a file
  // the parent picked would.
  import { onDestroy } from "svelte";
  import type { StudioMediaItem } from "../api/types.gen";
  import { BuilderError, duration } from "../builder";
  import { fits } from "../builder-copies.svelte";
  import { fitFailure } from "../builder-labels";
  import type { BuilderSession } from "../builder-session.svelte";
  import { fitTitles } from "../fit";
  import { getKeptPlan, keepAudio, madeTitle } from "../kept-audio";
  import { m } from "../paraglide/messages.js";
  import { recordingFile, recordLimit, type RecordType } from "../recording";
  import { Recorder, type RecordDevice } from "../recording.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    session,
    type,
    device,
    converts,
    onfiles,
    onclose,
  }: {
    session: BuilderSession;
    type: RecordType;
    device: RecordDevice;
    converts: boolean; // the server makes an MP3 of the recording
    onfiles: (files: File[]) => Promise<void>;
    onclose: () => void;
  } = $props();
  const id = $props.id();
  const limit = $derived(recordLimit(session.limits.track_seconds));
  const minutes = $derived(Math.floor(limit / 60));
  // svelte-ignore state_referenced_locally (one recorder for this sheet; its device, kind and limit are read once as it opens)
  const rec = new Recorder(device, type, recordLimit(session.limits.track_seconds));
  let sheet = $state<ReturnType<typeof Sheet>>();
  let title = $state(""),
    busy = $state(false),
    saved = $state<number | null>(null),
    error = $state(""),
    asking = $state<"" | "close" | "again">("");
  let kept: StudioMediaItem | null = null; // the recording once it is in Your files
  const stop = new AbortController();

  // The recording as an address the page can play and the parent can save from.
  let url = $state("");
  $effect(() => {
    const blob = rec.blob;
    if (!blob) return;
    const made = URL.createObjectURL(blob);
    url = made;
    return () => {
      url = "";
      URL.revokeObjectURL(made);
    };
  });

  const name = $derived(title.trim() || m.builder_record_name());
  const file = $derived(recordingFile(name, type.ending, new Date()));
  // There is a recording, or one being made, that closing would lose.
  const holding = $derived(
    rec.state === "recording" ||
      rec.state === "paused" ||
      rec.state === "ending" ||
      rec.state === "done",
  );

  function guard(): boolean {
    if (!holding || busy) return busy;
    asking = "close";
    return true;
  }

  function discard() {
    const then = asking;
    asking = "";
    kept = null;
    error = "";
    if (then === "close") {
      rec.close();
      sheet?.close();
    } else rec.discard();
  }

  // viaServer saves the recording to Your files and has the server make its chapter.
  async function viaServer(recording: File) {
    kept ??= await keepAudio(recording, (fraction) => (saved = fraction), stop.signal);
    saved = null;
    const plan = await getKeptPlan(kept.id, "whole", 0, 100);
    const titles = fitTitles(
      `${name}.${type.ending}`,
      plan.pieces.length,
      session.limits.title_max,
      (base, n) => m.builder_fit_part({ name: base, n }),
    );
    const made = madeTitle(
      plan,
      kept.id,
      { layout: "whole", target: 0, loudnorm: session.loudnorm },
      titles,
    );
    if (!fits(made, session.rows.length, session.limits)) throw new BuilderError("record_no_room");
    await session.addCopied(made);
  }

  // asFile adds the recording as a file the parent picked would be, under the name they
  // gave it and not its file's.
  async function asFile(recording: File) {
    const before = new Set(session.rows.map((row) => row.key));
    await onfiles([recording]);
    const row = session.rows.find((r) => !before.has(r.key));
    if (!row) throw new BuilderError("record_no_room");
    row.item.title = [...name].slice(0, session.limits.title_max).join("");
    session.changed();
  }

  async function add() {
    if (!rec.blob || busy) return;
    busy = true;
    error = "";
    asking = "";
    try {
      const recording = new File([rec.blob], file, { type: type.kept });
      if (converts) await viaServer(recording);
      else await asFile(recording);
      rec.close();
      sheet?.close();
    } catch (e) {
      error = e instanceof BuilderError ? e.code : "request_failed";
    } finally {
      busy = false;
      saved = null;
    }
  }

  function failure(code: string): string {
    switch (code) {
      case "record_denied":
        return m.record_failure_denied();
      case "record_no_microphone":
        return m.record_failure_no_microphone();
      case "record_in_use":
        return m.record_failure_in_use();
      case "record_empty":
        return m.record_failure_empty();
      default:
        return m.record_failure_other();
    }
  }

  onDestroy(() => {
    stop.abort();
    rec.close();
  });
</script>

<Sheet bind:this={sheet} title={m.builder_record_title()} {onclose} {guard}>
  <div class="record">
    {#if rec.state === "idle" || rec.state === "asking" || rec.state === "failed"}
      <p>{m.builder_record_intro()}</p>
      <p class="hint">{m.builder_record_limit({ minutes })}</p>
      {#if rec.state === "failed"}<Notice tone="warn">{failure(rec.error)}</Notice>{/if}
      {#if rec.state === "asking"}<p class="hint" role="status">
          {m.builder_record_asking()}
        </p>{/if}
      <div class="row">
        <Button
          variant="primary"
          icon="mic"
          label={m.builder_record_start()}
          pending={rec.state === "asking"}
          onclick={() => void rec.start()}
        />
      </div>
    {:else if rec.state !== "done"}
      <p class="clock" class:paused={rec.state === "paused"}>
        <span class="dot" aria-hidden="true"></span>
        <span role="timer" aria-label={m.builder_record_clock()}>{duration(rec.seconds)}</span>
      </p>
      <p class="hint" role="status">
        {rec.state === "paused" ? m.builder_record_paused() : m.builder_record_recording()}
      </p>
      <div class="row">
        {#if rec.state === "paused"}
          <Button icon="mic" label={m.builder_record_resume()} onclick={() => rec.resume()} />
        {:else}
          <Button
            icon="pause"
            label={m.builder_record_pause()}
            disabled={rec.state !== "recording"}
            onclick={() => rec.pause()}
          />
        {/if}
        <Button
          variant="primary"
          icon="stop"
          label={m.builder_record_stop()}
          disabled={rec.state === "ending"}
          onclick={() => rec.stop()}
        />
      </div>
    {:else}
      {#if rec.capped}<Notice>{m.builder_record_capped({ minutes })}</Notice>{/if}
      <p class="length">{m.builder_record_length({ duration: duration(rec.seconds) })}</p>
      {#if url}<audio controls src={url} aria-label={m.builder_record_listen()}></audio>{/if}
      <div class="field">
        <label for={id + "-name"}>{m.builder_record_name_label()}</label>
        <input
          id={id + "-name"}
          type="text"
          bind:value={title}
          placeholder={m.builder_record_name()}
          maxlength={session.limits.title_max}
          autocomplete="off"
          disabled={busy}
        />
      </div>
      {#if converts}<p class="hint">{m.builder_record_converts()}</p>{/if}
      {#if saved !== null}
        <p class="hint" role="status">
          {m.builder_record_saving({ percent: Math.round(saved * 100) })}
          <progress max="1" value={saved} aria-hidden="true"></progress>
        </p>
      {/if}
      {#if error}<Notice tone="error">
          {error === "record_no_room" ? m.builder_record_no_room() : fitFailure(error)}
        </Notice>{/if}
      <div class="row">
        <Button
          variant="primary"
          icon="plus"
          label={m.builder_record_add()}
          pending={busy}
          onclick={() => void add()}
        />
        <Button
          variant="quiet"
          icon="mic"
          label={m.builder_record_again()}
          disabled={busy}
          onclick={() => (asking = "again")}
        />
      </div>
      {#if url}<a class="save" href={url} download={file}>{m.builder_record_save_copy()}</a>{/if}
    {/if}
    {#if asking}
      <div class="leave" role="alertdialog" aria-labelledby={id + "-leave"}>
        <p id={id + "-leave"}>{m.builder_record_leave()}</p>
        <div class="row">
          <Button variant="danger" label={m.builder_record_discard()} onclick={discard} />
          <Button label={m.builder_record_keep()} onclick={() => (asking = "")} />
        </div>
      </div>
    {/if}
  </div>
</Sheet>

<style>
  .record {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.8rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .hint progress {
    display: block;
    width: 100%;
    margin-top: 0.3rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .clock {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    font-size: 2.4rem;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .dot {
    width: 0.9rem;
    height: 0.9rem;
    border-radius: 50%;
    background: var(--status-error);
  }
  .paused .dot {
    background: var(--text-secondary);
  }
  .length {
    font-weight: 600;
  }
  audio {
    width: 100%;
  }
  .field {
    display: grid;
    gap: 0.25rem;
  }
  .field label {
    font-weight: 600;
  }
  .field input {
    min-width: 0;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
    font-size: 1rem;
  }
  .save {
    justify-self: start;
    min-height: var(--hit-target);
    display: inline-flex;
    align-items: center;
    color: var(--accent-kit);
    text-decoration: underline;
  }
  .leave {
    display: grid;
    gap: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    padding: 0.75rem;
    background: var(--bg-surface-raised);
  }
</style>
