<script lang="ts">
  import type { GiftRef, LibraryView } from "../api/types.gen";
  import { setCardEmbargo } from "../library";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";

  let {
    gift,
    expected,
    enabled,
    initialDate = "",
    disabled = false,
    onrefresh,
    onbusy,
  }: {
    gift: GiftRef;
    expected: number;
    enabled: boolean;
    initialDate?: string;
    disabled?: boolean;
    onrefresh: (view: LibraryView) => void;
    onbusy?: (busy: boolean) => void;
  } = $props();
  let open = $state(false),
    saving = $state(false),
    failed = $state(false);
  let release = $state("manual"),
    date = $state(""),
    original = $state(0);
  function edit() {
    original = expected;
    release = expected > 0 ? "date" : expected === -2 || expected === -1 ? "manual" : "play";
    date = initialDate;
    failed = false;
    open = true;
  }
  async function save(event: SubmitEvent) {
    event.preventDefault();
    saving = true;
    failed = false;
    onbusy?.(true);
    try {
      onrefresh(
        await setCardEmbargo({
          gift,
          expected: original,
          release,
          date: release === "date" ? date : "",
        }),
      );
      open = false;
    } catch {
      failed = true;
    } finally {
      saving = false;
      onbusy?.(false);
    }
  }
</script>

{#if open}
  <form onsubmit={save}>
    <label>
      {m.embargo_release_rule()}<select bind:value={release} disabled={disabled || saving}>
        <option value="play">{m.embargo_play()}</option><option value="manual">
          {m.embargo_manual()}
        </option><option value="date">{m.embargo_specific_date()}</option>
      </select>
    </label>
    {#if release === "date"}<label>
        {m.embargo_reveal_date()}<input
          type="date"
          bind:value={date}
          required
          disabled={disabled || saving}
        />
      </label>{/if}
    {#if !enabled}<p>{m.embargo_switch_off()}</p>{:else if release !== "play"}<p>
        {m.embargo_preload_help()}
      </p>{/if}
    <Button
      type="submit"
      variant="primary"
      disabled={disabled || saving}
      label={m.embargo_save_card()}
    />
    <Button
      disabled={disabled || saving}
      label={m.embargo_cancel()}
      onclick={() => (open = false)}
    />
    {#if failed}<p role="alert">{m.embargo_card_failed()}</p>{/if}
  </form>
{:else}
  <Button
    variant="quiet"
    {disabled}
    label={expected === -2 ? m.embargo_place_card() : m.embargo_change_rule()}
    onclick={edit}
  />
{/if}

<style>
  form {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: end;
  }
  label {
    display: grid;
    gap: 0.25rem;
  }
  select,
  input {
    background: var(--bg-surface);
    min-height: var(--hit-target);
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
