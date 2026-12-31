<script lang="ts">
  import { m } from "../paraglide/messages.js";
  import Icon from "./Icon.svelte";
  import SignInAction from "./SignInAction.svelte";

  let {
    app,
    configured,
    paste = false,
    relay = false,
    status,
    ondone,
    recovering = false,
  }: {
    app: "players" | "studio";
    configured: boolean;
    paste?: boolean;
    relay?: boolean;
    recovering?: boolean;
    status: string;
    ondone: () => Promise<void>;
  } = $props();
  let studio = $derived(app === "studio");
  let heading = $derived(
    recovering
      ? studio
        ? m.nav_studio()
        : m.nav_players()
      : studio
        ? m.studio_setup_heading()
        : m.yoto_setup_heading(),
  );
</script>

<section aria-labelledby="connect-heading-{app}" class="grid gap-3">
  <h4 id="connect-heading-{app}" class="font-heading font-semibold">{heading}</h4>
  {#if recovering && status === "ok"}
    <details>
      <summary>{studio ? m.studio_connected() : m.yoto_connected()}</summary>
      <SignInAction {app} {configured} {paste} {relay} {status} {ondone} />
    </details>
  {:else}
    <p class="connection" class:ok={status === "ok"}>
      <Icon name={status === "ok" ? "check" : "alert"} />
      {status === "ok"
        ? studio
          ? m.studio_connected()
          : m.yoto_connected()
        : status === "needs_sign_in"
          ? m.yoto_needs_sign_in()
          : m.yoto_disconnected()}
    </p>
    {#key status}
      <SignInAction {app} {configured} {paste} {relay} {status} {ondone} />
    {/key}
  {/if}
</section>

<style>
  summary {
    min-height: var(--hit-target);
    padding-block: 0.6rem;
    cursor: pointer;
  }
  .connection {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    font-weight: 600;
    color: var(--status-warn);
  }
  .connection.ok {
    color: var(--status-ok);
  }
</style>
