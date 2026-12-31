<script lang="ts">
  import { onDestroy } from "svelte";
  import type { HardwareView, HardwareCopyPreview, PlayerView } from "../api/types.gen";
  import { previewCopy, applyCopy } from "../hardware-workflows";
  import { soundLabel, dayLabels } from "../hardware-labels";
  import { m } from "../paraglide/messages.js";
  type Row = {
    id: string;
    plan: HardwareCopyPreview | null;
    status: "preview" | "unchanged" | "failed" | "confirmed" | "working";
  };
  let {
    view,
    players,
    titles = new Map(),
    disabled,
    ondraft,
    onbusy,
    oncancel,
  }: {
    view: HardwareView;
    players: PlayerView[];
    titles?: ReadonlyMap<string, string>;
    disabled: boolean;
    ondraft: () => void;
    onbusy: (busy: boolean) => void;
    oncancel: () => void;
  } = $props();
  let opened = $state(false),
    working = $state(false);
  let indices = $state<number[]>([]),
    targets = $state<string[]>([]),
    rows = $state<Row[]>([]);
  let controller: AbortController | null = null;
  let active = true;
  const days = dayLabels();
  let destinations = $derived(players.filter((p) => p.id !== view.player_id));
  let visibleRows = $derived(rows.filter((r) => destinations.some((p) => p.id === r.id)));
  let canPreview = $derived(indices.length > 0 && targets.length > 0 && targets.length <= 10);
  let canApply = $derived(visibleRows.some((r) => r.status === "preview" && r.plan?.token));
  onDestroy(() => {
    active = false;
    controller?.abort();
    if (working) onbusy(false);
  });
  function begin() {
    if (disabled) return;
    opened = true;
    ondraft();
  }
  function cancel() {
    opened = false;
    rows = [];
    indices = [];
    targets = [];
    oncancel();
  }
  function name(id: string) {
    return destinations.find((p) => p.id === id)?.name ?? m.player_unnamed();
  }
  async function preview() {
    if (disabled || working || !canPreview) return;
    controller = new AbortController();
    working = true;
    rows = [];
    onbusy(true);
    for (const id of targets) {
      if (!active || controller.signal.aborted) break;
      if (!destinations.some((p) => p.id === id)) continue;
      try {
        const plan = await previewCopy(view, id, indices, controller.signal);
        if (active) rows.push({ id, plan, status: plan.token ? "preview" : "unchanged" });
      } catch {
        if (active) rows.push({ id, plan: null, status: "failed" });
      }
    }
    if (active) {
      working = false;
      onbusy(false);
    }
  }
  async function confirm() {
    if (disabled || working || !canApply) return;
    controller = new AbortController();
    working = true;
    onbusy(true);
    for (const row of rows) {
      if (!active || controller.signal.aborted) break;
      if (row.status !== "preview" || !row.plan) continue;
      if (!destinations.some((p) => p.id === row.id)) {
        row.status = "failed";
        continue;
      }
      row.status = "working";
      try {
        await applyCopy(row.plan, controller.signal);
        if (active) row.status = "confirmed";
      } catch {
        if (active) row.status = "failed";
      }
    }
    if (active) {
      working = false;
      onbusy(false);
    }
  }
  function label(status: Row["status"]): string {
    switch (status) {
      case "confirmed":
        return m.hw_copy_confirmed();
      case "unchanged":
        return m.hw_copy_unchanged();
      case "failed":
        return m.hw_workflow_failed();
      case "working":
        return m.hw_working();
      default:
        return m.hw_copy_ready();
    }
  }
</script>

<section class="grid gap-3 rounded border border-border p-3" aria-labelledby="copy-heading">
  <h4 id="copy-heading" class="font-semibold">{m.hw_copy_heading()}</h4>
  <p class="text-sm text-muted">{m.hw_copy_help()}</p>
  {#if !opened}<button
      type="button"
      class="min-h-11 justify-self-start rounded border border-border px-3"
      {disabled}
      onclick={begin}
    >
      {m.hw_copy_start()}
    </button>
  {:else}
    <fieldset disabled={disabled || working || rows.length > 0} class="grid min-w-0 gap-2">
      <legend class="mb-2 font-semibold">{m.hw_copy_choose_alarms()}</legend>
      {#each view.alarms as alarm (alarm.index)}
        {#if alarm.copyable}<label class="flex min-h-11 items-center gap-2">
            <input type="checkbox" value={alarm.index} bind:group={indices} />{alarm.setting.time} · {soundLabel(
              alarm.setting.sound,
              titles,
            )} · {alarm.setting.enabled ? m.hw_enabled() : m.hw_disabled()}
          </label>{/if}
      {/each}
    </fieldset>
    <p class="text-sm text-muted">{m.hw_copy_opaque()}</p>
    <fieldset disabled={disabled || working || rows.length > 0} class="grid min-w-0 gap-2">
      <legend class="mb-2 font-semibold">{m.hw_copy_choose_players()}</legend>
      {#each destinations as player (player.id)}<label class="flex min-h-11 items-center gap-2">
          <input type="checkbox" value={player.id} bind:group={targets} />{player.name ||
            m.player_unnamed()}
        </label>{/each}
    </fieldset>
    {#if !rows.length}<button
        type="button"
        class="min-h-11 justify-self-start rounded border border-border px-3"
        disabled={disabled || working || !canPreview}
        onclick={preview}
      >
        {m.hw_copy_preview()}
      </button>{/if}
    {#if working}<p role="status">{m.hw_working()}</p>{/if}
    <ul class="grid gap-3">
      {#each visibleRows as row (row.id)}<li class="rounded border border-border p-3">
          <h5 class="font-semibold">{name(row.id)}</h5>
          <p role="status">{label(row.status)}</p>
          {#if row.plan}
            <p>
              {m.hw_copy_counts({
                added: row.plan.added.length,
                duplicates: row.plan.duplicates,
                existing: row.plan.existing,
              })}
            </p>
            {#if row.plan.overlaps}<p>{m.hw_copy_overlaps({ count: row.plan.overlaps })}</p>{/if}
            {#if row.plan.unknown}<p>{m.hw_copy_unknown({ count: row.plan.unknown })}</p>{/if}
            <ul class="mt-2 grid gap-2">
              {#each row.plan.added as alarm, index (index)}<li>
                  {alarm.time} · {soundLabel(alarm.sound, titles)} · {m.hw_alarm_level({
                    value: alarm.volume,
                  })} · {alarm.enabled ? m.hw_enabled() : m.hw_disabled()}
                  <p class="text-sm">
                    {alarm.days
                      .map((on, i) => (on ? days[i] : ""))
                      .filter(Boolean)
                      .join(", ")}
                  </p>
                </li>{/each}
            </ul>
          {/if}
        </li>{/each}
    </ul>
    {#if canApply}<p class="text-sm">{m.hw_copy_warning()}</p>
      <button
        type="button"
        class="min-h-11 justify-self-start rounded border border-border bg-surface-raised px-3"
        disabled={disabled || working}
        onclick={confirm}
      >
        {m.hw_copy_confirm()}
      </button>{/if}
    <button
      type="button"
      class="min-h-11 justify-self-start rounded border border-border px-3"
      disabled={disabled || working}
      onclick={cancel}
    >
      {m.hw_copy_done()}
    </button>
  {/if}
</section>
