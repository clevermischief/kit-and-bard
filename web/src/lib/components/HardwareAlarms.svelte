<script lang="ts">
  import type { HardwareAlarmDraft, HardwareView, HardwareChange } from "../api/types.gen";
  import { newAlarm } from "../hardware";
  import { dayLabels, soundLabel } from "../hardware-labels";
  import { m } from "../paraglide/messages.js";
  import HardwareAlarmForm from "./HardwareAlarmForm.svelte";
  import type { AlarmCards } from "../alarm-cards.svelte";

  let {
    view,
    sounds,
    disabled,
    ondraft,
    oncancel,
    onsave,
  }: {
    view: HardwareView;
    sounds: AlarmCards;
    disabled: boolean;
    ondraft: () => void;
    oncancel: () => void;
    onsave: (change: HardwareChange) => Promise<boolean>;
  } = $props();
  $effect(() => {
    void sounds.load();
  });
  let draft = $state<HardwareAlarmDraft | null>(null);
  let index = $state<number | null>(null);
  let deleting = $state<number | null>(null);
  const days = dayLabels();
  function edit(i: number | null) {
    if (disabled) return;
    const setting = i === null ? newAlarm() : view.alarms[i]?.setting;
    if (!setting) return;
    draft = { ...setting, days: [...setting.days] };
    index = i;
    deleting = null;
    ondraft();
  }
  function cancel() {
    draft = null;
    index = null;
    deleting = null;
    oncancel();
  }
  async function save() {
    if (!draft || disabled) return;
    const change: HardwareChange = {
      revision: view.revision,
      action: index === null ? "alarm_add" : "alarm_update",
      alarm: draft,
    };
    if (index !== null) change.index = index;
    await onsave(change);
  }
  async function remove() {
    if (deleting === null || disabled) return;
    await onsave({ revision: view.revision, action: "alarm_delete", index: deleting });
  }
</script>

<section class="grid gap-3" aria-labelledby="hardware-alarms-heading">
  <h4 id="hardware-alarms-heading" class="font-semibold">{m.hw_alarms_heading()}</h4>
  <p class="text-sm text-muted">{m.hw_alarm_help()}</p>
  {#if !view.alarms_supported}<p>{m.hw_alarms_unavailable()}</p>
  {:else}
    {#if view.alarms.length === 0}<p>{m.hw_no_alarms()}</p>{/if}
    <ul class="grid gap-2">
      {#each view.alarms as alarm (alarm.index)}
        <li class="rounded border border-border p-3">
          {#if alarm.editable}
            <p class="font-semibold">
              {alarm.setting.time} · {soundLabel(alarm.setting.sound, sounds.titles)}
            </p>
            <p class="text-sm">
              {alarm.setting.days
                .map((on, i) => (on ? days[i] : ""))
                .filter(Boolean)
                .join(", ")}
            </p>
            <p class="text-sm">
              {alarm.setting.enabled ? m.hw_enabled() : m.hw_disabled()} · {m.hw_alarm_level({
                value: alarm.setting.volume,
              })}
            </p>
            <div class="mt-2 flex flex-wrap gap-2">
              <button
                type="button"
                class="min-h-11 rounded border border-border px-3"
                disabled={disabled || draft !== null || deleting !== null}
                onclick={() => edit(alarm.index)}
                aria-label={m.hw_edit_alarm_label({
                  time: alarm.setting.time,
                  number: alarm.index + 1,
                })}
              >
                {m.hw_edit()}
              </button>
              <button
                type="button"
                class="min-h-11 rounded border border-border px-3"
                disabled={disabled || draft !== null || deleting !== null}
                onclick={() => {
                  deleting = alarm.index;
                  ondraft();
                }}
                aria-label={m.hw_delete_alarm_label({
                  time: alarm.setting.time,
                  number: alarm.index + 1,
                })}
              >
                {m.hw_delete()}
              </button>
            </div>
          {:else}<p>{m.hw_unknown_alarm({ number: alarm.index + 1 })}</p>{/if}
        </li>
      {/each}
    </ul>
    {#if deleting !== null}
      <p>{m.hw_confirm_delete()}</p>
      <div class="flex flex-wrap gap-2">
        <button
          type="button"
          class="min-h-11 rounded border border-border px-3"
          {disabled}
          onclick={remove}
        >
          {m.hw_delete_confirm()}
        </button>
        <button
          type="button"
          class="min-h-11 rounded border border-border px-3"
          {disabled}
          onclick={cancel}
        >
          {m.hw_cancel()}
        </button>
      </div>
    {/if}
    {#if draft}
      <HardwareAlarmForm
        bind:draft
        {sounds}
        {disabled}
        onsave={() => void save()}
        oncancel={cancel}
      />
    {:else if deleting === null}
      <button
        type="button"
        class="min-h-11 justify-self-start rounded border border-border px-3"
        disabled={disabled || view.alarms.length >= 32}
        onclick={() => edit(null)}
      >
        {m.hw_add_alarm()}
      </button>
    {/if}
  {/if}
</section>
