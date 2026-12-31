<script lang="ts">
  import { onDestroy } from "svelte";
  import type { HardwareView, HardwareUndoPreview } from "../api/types.gen";
  import { previewUndo, applyUndo } from "../hardware-workflows";
  import { soundLabel, dayLabels } from "../hardware-labels";
  import { m } from "../paraglide/messages.js";
  let {
    view,
    titles = new Map(),
    disabled,
    ondraft,
    onbusy,
    oncancel,
    onrestored,
  }: {
    view: HardwareView;
    titles?: ReadonlyMap<string, string>;
    disabled: boolean;
    ondraft: () => void;
    onbusy: (busy: boolean) => void;
    oncancel: () => void;
    onrestored: (view: HardwareView) => void;
  } = $props();
  let plan = $state<HardwareUndoPreview | null>(null),
    failed = $state(false),
    working = $state(false);
  let controller: AbortController | null = null;
  let active = true;
  const days = dayLabels();
  onDestroy(() => {
    active = false;
    controller?.abort();
    if (working) onbusy(false);
  });
  async function preview() {
    if (disabled || working) return;
    controller = new AbortController();
    working = true;
    failed = false;
    ondraft();
    onbusy(true);
    try {
      const next = await previewUndo(view, controller.signal);
      if (active) plan = next;
    } catch {
      if (active) failed = true;
    } finally {
      if (active) {
        working = false;
        onbusy(false);
      }
    }
  }
  async function confirm() {
    if (!plan || disabled || working || failed) return;
    controller = new AbortController();
    working = true;
    onbusy(true);
    try {
      const next = await applyUndo(plan, controller.signal);
      if (active) onrestored(next);
    } catch {
      if (active) failed = true;
    } finally {
      if (active) {
        working = false;
        onbusy(false);
      }
    }
  }
  function cancel() {
    plan = null;
    failed = false;
    oncancel();
  }
</script>

<section class="grid gap-3 rounded border border-border p-3" aria-labelledby="undo-heading">
  <h4 id="undo-heading" class="font-semibold">{m.hw_undo_heading()}</h4>
  <p class="text-sm text-muted">{m.hw_undo_help()}</p>
  {#if view.undo_status === "available"}
    {#if !plan && !failed}<button
        type="button"
        class="min-h-11 justify-self-start rounded border border-border px-3"
        disabled={disabled || working}
        onclick={preview}
      >
        {m.hw_undo_preview()}
      </button>{/if}
  {:else}<p class="text-sm">{m.hw_undo_unavailable()}</p>{/if}
  {#if working}<p role="status">{m.hw_working()}</p>{/if}
  {#if failed}<p role="alert">{m.hw_workflow_failed()}</p>{/if}
  {#if plan}
    <p>{m.hw_undo_saved({ time: new Date(plan.saved_at).toLocaleString() })}</p>
    <p class="text-sm">{m.hw_undo_warning()}</p>
    <dl class="grid gap-2">
      {#if plan.changed_fields.includes("maxVolumeLimit")}<div>
          <dt>{m.hw_day_max()}</dt>
          <dd>{plan.restore.day_max}</dd>
        </div>{/if}
      {#if plan.changed_fields.includes("nightMaxVolumeLimit")}<div>
          <dt>{m.hw_night_max()}</dt>
          <dd>{plan.restore.night_max}</dd>
        </div>{/if}
      {#if plan.changed_fields.includes("dayTime")}<div>
          <dt>{m.hw_day_starts()}</dt>
          <dd>{plan.restore.day_starts}</dd>
        </div>{/if}
      {#if plan.changed_fields.includes("nightTime")}<div>
          <dt>{m.hw_night_starts()}</dt>
          <dd>{plan.restore.night_starts}</dd>
        </div>{/if}
    </dl>
    {#if plan.changed_fields.includes("alarms")}
      <p class="font-semibold">{m.hw_undo_alarms({ count: plan.restore.alarms.length })}</p>
      <ul class="grid gap-2">
        {#each plan.restore.alarms as alarm (alarm.index)}<li>
            {#if alarm.editable}{alarm.setting.time} · {soundLabel(alarm.setting.sound, titles)} · {m.hw_alarm_level(
                { value: alarm.setting.volume },
              )} · {alarm.setting.enabled ? m.hw_enabled() : m.hw_disabled()}
              <p class="text-sm">
                {alarm.setting.days
                  .map((on, i) => (on ? days[i] : ""))
                  .filter(Boolean)
                  .join(", ")}
              </p>
            {:else}{m.hw_unknown_alarm({ number: alarm.index + 1 })}{/if}
          </li>{/each}
      </ul>
    {/if}
    <button
      type="button"
      class="min-h-11 justify-self-start rounded border border-border bg-surface-raised px-3"
      disabled={disabled || working || failed}
      onclick={confirm}
    >
      {m.hw_undo_confirm()}
    </button>
  {/if}
  {#if plan || failed}<button
      type="button"
      class="min-h-11 justify-self-start rounded border border-border px-3"
      disabled={disabled || working}
      onclick={cancel}
    >
      {m.hw_workflow_cancel()}
    </button>{/if}
</section>
