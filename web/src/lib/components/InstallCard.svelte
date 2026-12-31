<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import { getInstall, installWay } from "../install.svelte";
  import { environment } from "../push";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  // Settings' install help: the browser's own Install app dialog where it offers one,
  // the Home Screen steps on an iPhone or iPad, a pointer to the browser menu elsewhere, and the
  // HTTPS note on a plain address. Nothing shows inside the installed app.
  const helper = getInstall();
  const env = environment();
  const way = $derived(installWay(env, helper?.prompt ?? false, helper?.installed ?? false));
</script>

{#if way !== "standalone"}
  <section class="install" aria-labelledby="install-heading">
    <Icon name="phone" size="1.4rem" />
    <div class="text">
      <h3 id="install-heading">{m.install_title()}</h3>
      {#if way === "installed"}
        <p role="status">{m.install_done()}</p>
      {:else if way === "prompt" && helper}
        <p>{m.install_body()}</p>
        <div>
          <Button
            variant="primary"
            icon="download"
            label={m.install_button()}
            pending={helper.busy}
            onclick={() => void helper.install()}
          />
        </div>
      {:else if way === "apple"}
        <p>{m.install_apple_intro()}</p>
        <ol>
          <li>{m.install_apple_share()}</li>
          <li>{m.install_apple_add()}</li>
          <li>{m.install_apple_open()}</li>
        </ol>
        <p class="hint">{m.install_apple_alerts()}</p>
      {:else if way === "menu"}
        <p>{m.install_menu()}</p>
      {:else}
        <p>{m.https_parent_notice()}</p>
      {/if}
    </div>
  </section>
{/if}

<style>
  .install {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0.8rem;
    align-items: start;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  .install > :global(svg) {
    margin-top: 0.1rem;
    color: var(--accent-kit);
  }
  .text {
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.05rem;
    font-weight: 700;
  }
  p {
    color: var(--text-secondary);
  }
  ol {
    display: grid;
    gap: 0.25rem;
    padding-inline-start: 1.3rem;
    list-style: decimal;
  }
  .hint {
    font-size: 0.875rem;
  }
</style>
