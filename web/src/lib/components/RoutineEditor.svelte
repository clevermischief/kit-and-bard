<script lang="ts">
  // Creates or edits one routine. The server validates the whole definition and names the
  // field and step it refuses; a save from a stale copy is refused as changed.
  import type { LibraryCard, RoutineInput, RoutineView, Step } from "../api/types.gen";
  import {
    RoutineError,
    STEP_TYPES,
    createRoutine,
    deleteRoutine,
    moveStep,
    newStep,
    updateRoutine,
    type StepType,
  } from "../routines";
  import { stepLabel } from "../routine-labels";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import RoutineSchedule from "./RoutineSchedule.svelte";
  import RoutineStepEditor from "./RoutineStepEditor.svelte";

  let {
    routine,
    start,
    cards,
    favourites,
    routines,
    players,
    maxSteps,
    maxTimes,
    onsaved,
    ondeleted,
    oncancel,
  }: {
    routine: RoutineView | null;
    start: RoutineInput;
    cards: LibraryCard[];
    favourites: ReadonlySet<string>;
    routines: RoutineView[];
    players: { id: string; name: string }[];
    maxSteps: number;
    maxTimes: number;
    onsaved: (saved: RoutineView) => void;
    ondeleted: (id: number) => void;
    oncancel: () => void;
  } = $props();
  // The form edits its own copy; the parent's view stays as saved until the server agrees.
  // svelte-ignore state_referenced_locally (the form edits an isolated draft copy until saved)
  let input = $state<RoutineInput>(structuredClone(start));
  let adding = $state<StepType>("wait");
  let busy = $state(false),
    confirmDelete = $state(false);
  let error = $state<RoutineError | null>(null);
  const id = $props.id();

  const fields: Record<string, () => string> = {
    name: m.routine_field_name,
    days: m.routine_field_days,
    times: m.routine_field_times,
    players: m.routine_field_players,
    steps: m.routine_field_steps,
    level: m.routine_field_level,
    from: m.routine_field_level,
    seconds: m.routine_field_time,
    after_seconds: m.routine_field_time,
    colour: m.routine_field_colour,
    card: m.routine_field_card,
    keys: m.routine_field_card,
    scope: m.routine_field_card,
    pauses: m.routine_field_pauses,
    routine: m.routine_field_routine,
  };

  function message(e: RoutineError): string {
    switch (e.code) {
      case "invalid_routine": {
        const field = (fields[e.field] ?? m.routine_field_other)();
        return e.step > 0
          ? m.routine_error_step({ step: e.step, field })
          : m.routine_error_field({ field });
      }
      case "routine_changed":
        return m.routine_error_changed();
      case "routine_in_use":
        return m.routine_error_in_use();
      case "too_many_routines":
        return m.routine_error_too_many();
      case "routine_not_found":
        return m.routine_error_not_found();
      default:
        return m.routine_error_unavailable();
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    busy = true;
    error = null;
    try {
      onsaved(routine ? await updateRoutine(routine.id, input) : await createRoutine(input));
    } catch (e) {
      error = e instanceof RoutineError ? e : new RoutineError("request_failed");
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!routine) return;
    busy = true;
    error = null;
    try {
      await deleteRoutine(routine.id);
      ondeleted(routine.id);
    } catch (e) {
      error = e instanceof RoutineError ? e : new RoutineError("request_failed");
      confirmDelete = false;
    } finally {
      busy = false;
    }
  }

  const replaceSteps = (steps: Step[]) => (input.steps = steps);
</script>

<form class="editor" aria-labelledby={id + "-title"} onsubmit={save}>
  <h3 id={id + "-title"}>
    {routine ? m.routine_edit_title({ name: routine.name }) : m.routine_new_title()}
  </h3>
  <RoutineSchedule bind:input {players} {maxTimes} />

  <fieldset class="steps">
    <legend>{m.routine_steps()}</legend>
    <ol>
      {#each input.steps as step, i (i)}
        <li class:flagged={error?.step === i + 1}>
          <div class="step-head">
            <strong>{i + 1}. {stepLabel(step.type)}</strong>
            <span class="tools">
              <Button
                iconOnly
                icon="up"
                variant="quiet"
                label={m.routine_step_up()}
                disabled={i === 0}
                onclick={() => replaceSteps(moveStep(input.steps, i, -1))}
              />
              <Button
                iconOnly
                icon="chevron"
                variant="quiet"
                label={m.routine_step_down()}
                disabled={i === input.steps.length - 1}
                onclick={() => replaceSteps(moveStep(input.steps, i, 1))}
              />
              <Button
                iconOnly
                icon="close"
                variant="quiet"
                label={m.routine_step_remove()}
                onclick={() => replaceSteps(input.steps.filter((_, j) => j !== i))}
              />
            </span>
          </div>
          <RoutineStepEditor
            bind:step={() => step, (value) => (input.steps[i] = value)}
            {cards}
            {favourites}
            {routines}
            self={routine?.id ?? 0}
          />
        </li>
      {/each}
    </ol>
    {#if input.steps.length === 0}<p class="hint">{m.routine_no_steps()}</p>{/if}
    {#if input.steps.length < maxSteps}
      <div class="add">
        <select aria-label={m.routine_step_kind()} bind:value={adding}>
          {#each STEP_TYPES as type (type)}<option value={type}>{stepLabel(type)}</option>{/each}
        </select>
        <Button
          icon="plus"
          label={m.routine_step_add()}
          onclick={() => replaceSteps([...input.steps, newStep(adding)])}
        />
      </div>
    {/if}
  </fieldset>

  {#if error}<Notice tone="error">{message(error)}</Notice>{/if}
  <div class="actions">
    <Button type="submit" variant="primary" label={m.routine_save()} pending={busy} />
    <Button variant="quiet" label={m.routine_cancel()} disabled={busy} onclick={oncancel} />
    {#if routine}
      {#if confirmDelete}<Button
          variant="danger"
          label={m.routine_delete_confirm()}
          pending={busy}
          onclick={() => void remove()}
        />
      {:else}<Button
          variant="danger"
          label={m.routine_delete()}
          disabled={busy}
          onclick={() => (confirmDelete = true)}
        />{/if}
    {/if}
  </div>
</form>

<style>
  .editor {
    display: grid;
    gap: 1rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.2rem;
    font-weight: 700;
    overflow-wrap: anywhere;
  }
  .steps {
    display: grid;
    gap: 0.6rem;
    border: 0;
    padding: 0;
    margin: 0;
  }
  legend {
    font-size: 0.85rem;
    font-weight: 600;
    margin-bottom: 0.4rem;
  }
  ol {
    display: grid;
    gap: 0.6rem;
    list-style: none;
    padding: 0;
    margin: 0;
  }
  li {
    display: grid;
    gap: 0.5rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }
  li.flagged {
    border-color: var(--status-error);
  }
  .step-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .tools {
    display: flex;
  }
  .add {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  select {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.6rem;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
