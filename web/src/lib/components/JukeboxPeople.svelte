<script lang="ts">
  // Which listener profiles a jukebox shows, for Who's listening, Most popular and Pick for me,
  // and the look its page opens in. Names show on the jukebox screen, so the
  // parent chooses who appears there; everyone by default.
  import type { Listener } from "../api/types.gen";
  import { JUKEBOX_PEOPLE, type JukeboxPeople } from "../api-keys";
  import { THEMES, type Theme } from "../theme";
  import { m } from "../paraglide/messages.js";

  let {
    people = $bindable(),
    ids = $bindable(),
    theme = $bindable(),
    profiles,
    max,
  }: {
    people: string;
    ids: number[];
    theme: string;
    profiles: Listener[];
    max: number;
  } = $props();
  const id = $props.id();
  const labels: Record<JukeboxPeople, () => string> = {
    all: m.jukebox_people_all,
    chosen: m.jukebox_people_chosen,
    none: m.jukebox_people_none,
  };
  const looks: Record<Theme, () => string> = {
    system: m.theme_system,
    light: m.theme_light,
    dark: m.theme_dark,
    dim: m.theme_dim,
  };

  function toggle(person: number, on: boolean) {
    ids = on ? (ids.length < max ? [...ids, person] : ids) : ids.filter((item) => item !== person);
  }
</script>

<fieldset>
  <legend>{m.jukebox_people()}</legend>
  {#each JUKEBOX_PEOPLE as option (option)}
    <label class="check">
      <input type="radio" name={id + "-people"} value={option} bind:group={people} />{labels[
        option
      ]()}
    </label>
  {/each}
  {#if people === "chosen"}
    <div class="nested">
      {#each profiles as profile (profile.id)}
        <label class="check">
          <input
            type="checkbox"
            checked={ids.includes(profile.id)}
            onchange={(event) => toggle(profile.id, event.currentTarget.checked)}
          />{profile.name}
        </label>
      {/each}
    </div>
  {/if}
  <p class="hint">{m.jukebox_people_help()}</p>
</fieldset>
<label class="look">
  {m.jukebox_theme()}
  <select bind:value={theme}>
    {#each THEMES as option (option)}<option value={option}>{looks[option]()}</option>{/each}
  </select>
</label>
<p class="hint">{m.jukebox_theme_help()}</p>

<style>
  fieldset {
    display: grid;
    gap: 0.2rem;
    border: 0;
    padding: 0;
    margin: 0;
    min-width: 0;
  }
  legend {
    font-size: 0.875rem;
    font-weight: 600;
    margin-bottom: 0.35rem;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
    font-size: 0.875rem;
  }
  .nested {
    padding-inline-start: 1.5rem;
    display: grid;
    gap: 0.2rem;
  }
  .look {
    display: grid;
    gap: 0.25rem;
    font-size: 0.875rem;
  }
  select {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem 0.6rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin: 0;
  }
</style>
