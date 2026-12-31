<script lang="ts">
  import type { HardwareAlarmDraft } from "../api/types.gen";
  import type { AlarmCards } from "../alarm-cards.svelte";
  import { alarmSounds } from "../hardware";
  import { dayLabels, soundLabel } from "../hardware-labels";
  import { pickerCards } from "../library";
  import { m } from "../paraglide/messages.js";

  let {
    draft = $bindable(),
    sounds,
    disabled,
    onsave,
    oncancel,
  }: {
    draft: HardwareAlarmDraft;
    sounds: AlarmCards;
    disabled: boolean;
    onsave: () => void;
    oncancel: () => void;
  } = $props();
  const days = dayLabels();
  const id = $props.id();
  const CARD = "card";
  // A sound that is not a preset is a library card.
  let card = $state(!alarmSounds.includes(draft.sound));
  let filter = $state("");
  let valid = $derived(draft.days.some(Boolean) && draft.sound !== "");
  const shown = $derived(pickerCards(sounds.cards, filter, draft.sound));

  function pickKind(value: string) {
    card = value === CARD;
    draft.sound = card ? "" : value;
  }
</script>

<form
  onsubmit={(event) => {
    event.preventDefault();
    if (valid && !disabled) onsave();
  }}
  class="grid gap-3"
>
  <fieldset {disabled} class="grid min-w-0 gap-3 rounded border border-border p-3">
    <legend class="px-1 font-semibold">{m.hw_alarm_details()}</legend>
    <label class="grid gap-1">
      {m.hw_alarm_time()}
      <input
        type="time"
        required
        bind:value={draft.time}
        class="min-h-11 w-40 rounded border border-border bg-surface px-3"
      />
    </label>
    <fieldset class="flex min-w-0 flex-wrap gap-2">
      <legend class="mb-1">{m.hw_repeat()}</legend>
      {#each days as label, index (label)}
        <label class="flex min-h-11 items-center gap-2 rounded border border-border px-2">
          <input type="checkbox" bind:checked={draft.days[index]} />{label}
        </label>
      {/each}
    </fieldset>
    {#if !draft.days.some(Boolean)}<p class="text-sm">{m.hw_day_required()}</p>{/if}
    <label class="grid gap-1">
      {m.hw_sound()}
      <select
        aria-label={m.hw_sound()}
        value={card ? CARD : draft.sound}
        onchange={(event) => pickKind(event.currentTarget.value)}
        class="min-h-11 min-w-0 max-w-full rounded border border-border bg-surface px-3"
      >
        <optgroup label={m.hw_sound_presets()}>
          {#each alarmSounds as sound (sound)}<option value={sound}>
              {soundLabel(sound)}
            </option>{/each}
        </optgroup>
        <option value={CARD}>{m.hw_sound_library_card()}</option>
      </select>
    </label>
    {#if card}
      <div class="grid min-w-0 gap-2">
        <label class="grid gap-1" for={id + "-filter"}>{m.hw_sound_card_filter()}</label>
        <input
          id={id + "-filter"}
          type="search"
          bind:value={filter}
          class="min-h-11 min-w-0 max-w-full rounded border border-border bg-surface px-3"
        />
        <label class="grid gap-1">
          {m.hw_sound_choose_card()}
          <select
            aria-label={m.hw_sound_choose_card()}
            bind:value={draft.sound}
            class="min-h-11 min-w-0 max-w-full rounded border border-border bg-surface px-3"
          >
            <option value="" disabled>{m.hw_sound_card_pick()}</option>
            {#if draft.sound && !sounds.titles.has(draft.sound)}<option value={draft.sound}>
                {soundLabel(draft.sound)}
              </option>{/if}
            {#each shown as c (c.id)}<option value={c.id}>{c.title || c.id}</option>{/each}
          </select>
        </label>
        {#if sounds.failed}<p class="text-sm" role="alert">{m.hw_sound_cards_failed()}</p>{/if}
        <p class="text-sm" role="note">{m.hw_sound_card_warning()}</p>
      </div>
    {/if}
    <label class="grid gap-1">
      {m.hw_alarm_volume()}
      <input
        type="number"
        min="0"
        max="16"
        required
        bind:value={draft.volume}
        class="min-h-11 w-24 rounded border border-border bg-surface px-3"
      />
    </label>
    <label class="flex min-h-11 items-center gap-2">
      <input type="checkbox" bind:checked={draft.enabled} />{m.hw_alarm_enabled()}
    </label>
    <p class="text-sm text-muted">{m.hw_alarm_volume_help()}</p>
    <div class="flex flex-wrap gap-2">
      <button
        class="min-h-11 rounded border border-border bg-surface-raised px-3"
        disabled={!valid}
      >
        {m.hw_save_alarm()}
      </button>
      <button type="button" class="min-h-11 rounded border border-border px-3" onclick={oncancel}>
        {m.hw_cancel()}
      </button>
    </div>
  </fieldset>
</form>
