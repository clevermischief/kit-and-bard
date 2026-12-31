<script lang="ts">
  // How a card made here gets onto a blank card. It is done in Yoto's own app; these
  // are the steps Yoto's help pages give, in the words of its menus.
  import { m } from "../paraglide/messages.js";

  let { several = false }: { several?: boolean } = $props();
</script>

<ol class="steps">
  <li>{m.studio_link_step_open()}</li>
  <li>{m.studio_link_step_find()}</li>
  <li>{m.studio_link_step_choose()}</li>
  <li>{m.studio_link_step_wait()}</li>
  <li>{m.studio_link_step_play()}</li>
</ol>
{#if several}<p class="note">{m.studio_link_each()}</p>{/if}
<p class="note">{m.studio_link_note()}</p>

<style>
  .steps {
    display: grid;
    gap: 0.6rem;
    margin: 0;
    padding-left: 1.4rem;
    list-style: decimal;
  }
  .steps li::marker {
    font-weight: 700;
    color: var(--accent-kit);
  }
  .note {
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
</style>
