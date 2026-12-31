<script lang="ts">
  import type { PlayerPreference } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import ShellColourPicker from "./ShellColourPicker.svelte";
  let {
    player,
    onchange,
  }: {
    player: PlayerPreference;
    onchange: (
      patch: Partial<Pick<PlayerPreference, "alias" | "shell_colour" | "history_paused">>,
    ) => void;
  } = $props();
</script>

<label class="grid gap-1 text-sm">
  {m.player_preferences_alias()}
  <input
    class="min-h-11 min-w-0 max-w-md rounded border border-border bg-surface-raised px-3"
    value={player.alias}
    maxlength="80"
    placeholder={player.name}
    oninput={(event) => onchange({ alias: event.currentTarget.value })}
  />
</label>
<ShellColourPicker
  value={player.shell_colour}
  onchange={(shell_colour) => onchange({ shell_colour })}
/>
<label class="flex min-h-11 items-center gap-2">
  <input
    type="checkbox"
    checked={player.history_paused}
    onchange={(event) => onchange({ history_paused: event.currentTarget.checked })}
  />
  {m.player_history_paused()}
</label>
<p class="text-sm text-muted">{m.player_history_paused_help()}</p>
