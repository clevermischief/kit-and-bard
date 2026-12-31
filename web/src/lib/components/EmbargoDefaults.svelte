<script lang="ts">
  import { untrack } from "svelte";
  import type { EmbargoPolicy, LibraryView } from "../api/types.gen";
  import { saveEmbargoPolicy } from "../library";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    policy,
    disabled,
    onrefresh,
    onbusy,
  }: {
    policy: EmbargoPolicy;
    disabled: boolean;
    onrefresh: (view: LibraryView) => void;
    onbusy: (busy: boolean) => void;
  } = $props();
  const draft = $state(untrack(() => ({ ...policy })));
  let failed = $state(false);
  let changed = $derived(
    draft.scope !== policy.scope || draft.release !== policy.release || draft.days !== policy.days,
  );
  async function save(event: SubmitEvent) {
    event.preventDefault();
    onbusy(true);
    failed = false;
    try {
      onrefresh(
        await saveEmbargoPolicy({
          ...draft,
          days: draft.release === "delay" ? draft.days : policy.days,
        }),
      );
    } catch {
      failed = true;
    } finally {
      onbusy(false);
    }
  }
</script>

<form onsubmit={save}>
  <label>
    {m.embargo_scope()}<select aria-label={m.embargo_scope()} bind:value={draft.scope} {disabled}>
      <option value="official">{m.embargo_catalog()}</option><option value="myo">
        {m.library_myo()}
      </option><option value="all">{m.embargo_all()}</option>
    </select>
  </label>
  <label>
    {m.embargo_release_rule()}<select
      aria-label={m.embargo_release_rule()}
      bind:value={draft.release}
      {disabled}
    >
      <option value="play">{m.embargo_play()}</option><option value="delay">
        {m.embargo_delay()}
      </option><option value="manual">{m.embargo_manual()}</option>
    </select>
  </label>
  {#if draft.release === "delay"}<label>
      {m.embargo_days()}<input
        required
        type="number"
        min="1"
        max="3650"
        step="1"
        bind:value={draft.days}
        {disabled}
      />
    </label>{/if}
  <p>{m.embargo_defaults_help()}</p>
  <Button label={m.embargo_save_defaults()} type="submit" disabled={disabled || !changed} />
  {#if failed}<p role="alert">{m.library_embargo_save_failed()}</p>{/if}
</form>

<style>
  form {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    gap: 0.75rem;
  }
  label {
    display: grid;
    gap: 0.3rem;
  }
  select,
  input {
    min-height: var(--hit-target);
    max-width: 100%;
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem;
  }
  p {
    flex-basis: 100%;
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
</style>
