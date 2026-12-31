<script lang="ts">
  import { changeQuarantine, getLibrary } from "../library";
  import type { LibraryView } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";

  let {
    enabled,
    disabled = false,
    onbusy,
    onrefresh,
  }: {
    enabled: boolean;
    disabled?: boolean;
    onbusy?: (value: boolean) => void;
    onrefresh: (value: LibraryView) => void;
  } = $props();
  const id = $props.id();
  let saving = $state(false),
    failed = $state(false);

  async function change(input: HTMLInputElement) {
    const next = input.checked;
    input.checked = enabled;
    saving = true;
    failed = false;
    onbusy?.(true);
    try {
      onrefresh(await changeQuarantine({ enabled: next, release: [] }));
    } catch {
      failed = true;
      try {
        onrefresh(await getLibrary());
      } catch {
        /* Keep the last confirmed value. */
      }
    } finally {
      saving = false;
      onbusy?.(false);
    }
  }
</script>

<div class="preference">
  <label>
    <input
      type="checkbox"
      checked={enabled}
      disabled={saving || disabled}
      aria-describedby={id}
      onchange={(event) => void change(event.currentTarget)}
    />{m.library_quarantine_enabled()}
  </label>
  <p {id}>{m.library_embargo_setting_help()}</p>
  {#if failed}<p role="alert">{m.library_embargo_save_failed()}</p>{/if}
</div>

<style>
  .preference {
    display: grid;
    gap: 0.2rem;
    max-width: 42rem;
  }
  label {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    min-height: var(--hit-target);
    cursor: pointer;
    font-weight: 600;
  }
  input {
    width: 1.1rem;
    height: 1.1rem;
    flex: none;
    accent-color: var(--accent-kit);
  }
  p {
    font-size: 0.875rem;
    color: var(--text-secondary);
  }
</style>
