<script lang="ts">
  // The first-run setup guide: each sign-in with a page before it explaining why and
  // what Yoto will ask for, then the address and what plain HTTP loses, the timezone (only when
  // TZ does not set it) and alerts on this phone. This component holds the order.
  import { onMount } from "svelte";
  import { getAccount, getSetup } from "../api";
  import type { SetupStatus } from "../api/types.gen";
  import { getTimezone } from "../timezone";
  import {
    canContinue,
    firstStep,
    next,
    previous,
    progress,
    steps,
    type GuideStep,
  } from "../setup-wizard";
  import { m } from "../paraglide/messages.js";
  import AccountConnect from "./AccountConnect.svelte";
  import Button from "./Button.svelte";
  import CheckinCard from "./CheckinCard.svelte";
  import GuideAddress from "./GuideAddress.svelte";
  import GuideAlerts from "./GuideAlerts.svelte";
  import GuideTimezone from "./GuideTimezone.svelte";
  import GuideWhy from "./GuideWhy.svelte";

  let { onclose }: { onclose: (finished: boolean) => void } = $props();
  let setup = $state<SetupStatus | null>(null);
  let account = $state(""),
    studioAccount = $state("");
  let askTimezone = $state(false);
  let step = $state<GuideStep>("players_why");
  let failed = $state(false);
  let heading = $state<HTMLHeadingElement | null>(null);
  let players = $derived(setup?.modules.includes("players") ?? true);
  let studio = $derived(setup?.modules.includes("studio") ?? false);
  let list = $derived(steps(studio, askTimezone, players));
  let linked = $derived({ players: account === "ok", studio: studioAccount === "ok" });
  let place = $derived(progress(list, step));

  async function refresh() {
    failed = false;
    try {
      const [status, grant] = await Promise.all([getSetup(), getAccount()]);
      setup = status;
      account = grant.status;
      studioAccount = grant.studio;
    } catch {
      failed = true;
    }
  }

  async function timezoneNeeded(): Promise<boolean> {
    try {
      const choice = await getTimezone();
      return choice.timezone === "" && !choice.server_set;
    } catch {
      return false;
    }
  }

  onMount(() => {
    void (async () => {
      await refresh();
      const ask = players ? await timezoneNeeded() : false;
      askTimezone = ask;
      step = firstStep(steps(studio, ask, players), linked);
    })();
    // The Yoto sign-in opens in another tab; coming back re-checks the account.
    const back = () => {
      void refresh();
    };
    window.addEventListener("focus", back);
    return () => window.removeEventListener("focus", back);
  });

  function go(target: GuideStep | undefined) {
    if (!target) {
      onclose(true);
      return;
    }
    step = target;
    heading?.focus();
  }
</script>

<section class="guide" aria-labelledby="guide-heading">
  <!-- The welcome scene opens the guide; later steps keep the page short on a phone. -->
  {#if step === list[0]}<img class="hero" src="/hero.svg" alt="" width="1200" height="720" />{/if}
  <header class="top">
    <h2 id="guide-heading" class="font-heading" tabindex="-1" bind:this={heading}>
      {m.guide_heading()}
    </h2>
    {#if step === list[0]}<p class="tagline">{m.guide_tagline()}</p>{/if}
    {#if setup}
      <div class="where">
        <ol class="dots" aria-hidden="true">
          {#each Array.from({ length: place.total }, (_, index) => index + 1) as dot (dot)}<li
              class:done={dot < place.step}
              class:now={dot === place.step && !place.before}
            ></li>{/each}
        </ol>
        <p class="progress">
          {place.before
            ? m.guide_before_step({ step: place.step })
            : m.guide_progress({ step: place.step, total: place.total })}
        </p>
      </div>
    {/if}
  </header>
  {#if !setup && !failed}<p role="status">{m.guide_loading()}</p>{/if}
  {#if failed && !setup}<p role="alert">{m.guide_failed()}</p>
    <Button label={m.guide_retry()} onclick={() => void refresh()} />{/if}
  {#if setup}
    <div class="body">
      {#if step === "players_why"}<GuideWhy app="players" />
      {:else if step === "players_signin"}
        <h3>{studio ? m.guide_signin_title_players() : m.guide_signin_title()}</h3>
        <p class="hint">{m.guide_signin_help()}</p>
        <AccountConnect
          app="players"
          configured={setup.yoto_configured}
          paste={setup.paste_callback}
          relay={setup.using_relay}
          status={account}
          ondone={refresh}
        />
      {:else if step === "studio_why"}<GuideWhy app="studio" />
      {:else if step === "studio_signin"}
        <h3>{m.guide_signin_title_studio()}</h3>
        <p class="hint">{m.guide_signin_help()}</p>
        <AccountConnect
          app="studio"
          configured={setup.studio_configured}
          paste={setup.studio_paste_callback}
          relay={setup.studio_using_relay}
          status={studioAccount}
          ondone={refresh}
        />
      {:else if step === "https"}<GuideAddress https={setup.https} />
      {:else if step === "timezone"}<GuideTimezone />
      {:else if step === "alerts"}<GuideAlerts />
      {:else}<CheckinCard compact />{/if}
    </div>
    <footer class="actions">
      <span class="later">
        <Button variant="quiet" label={m.guide_later()} onclick={() => onclose(false)} />
      </span>
      {#if previous(list, step)}<Button
          label={m.guide_back()}
          onclick={() => go(previous(list, step))}
        />{/if}
      <Button
        variant="primary"
        label={next(list, step) ? m.guide_continue() : m.guide_finish()}
        disabled={!canContinue(step, linked)}
        onclick={() => go(next(list, step))}
      />
    </footer>
  {:else}
    <footer class="actions">
      <span class="later">
        <Button variant="quiet" label={m.guide_later()} onclick={() => onclose(false)} />
      </span>
    </footer>
  {/if}
</section>

<style>
  .guide {
    display: grid;
    gap: 1.25rem;
    max-width: 40rem;
    margin-inline: auto;
    padding: 1.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    box-shadow: var(--shadow-raised);
    overflow: hidden;
  }
  .hero {
    display: block;
    width: calc(100% + 3rem);
    max-width: none;
    margin: -1.5rem -1.5rem 0;
    aspect-ratio: 5 / 3;
    object-fit: cover;
    filter: brightness(var(--art-brightness, 1));
  }
  .top {
    display: grid;
    gap: 0.4rem;
  }
  h2 {
    font-size: 1.6rem;
    font-weight: 800;
    letter-spacing: -0.03em;
    line-height: 1.15;
    outline: none;
  }
  .tagline {
    font-size: 1.05rem;
    color: var(--text-secondary);
  }
  .where {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
    margin-top: 0.25rem;
  }
  .dots {
    display: flex;
    gap: 0.35rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .dots li {
    width: 1.4rem;
    height: 0.4rem;
    border-radius: 999px;
    background: var(--border-subtle);
  }
  .dots .done {
    background: color-mix(in srgb, var(--accent-kit) 55%, var(--border-subtle));
  }
  .dots .now {
    background: var(--accent-kit);
  }
  .progress,
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .body {
    display: grid;
    gap: 0.85rem;
  }
  .body :global(h3) {
    font-family: var(--font-heading);
    font-size: 1.15rem;
    font-weight: 700;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem;
    border-top: 1px solid var(--border-subtle);
    padding-top: 1rem;
  }
  .later {
    margin-inline-end: auto;
  }
  @media (max-width: 639px) {
    .guide {
      padding: 1.1rem;
      border-radius: var(--radius-md);
    }
    .hero {
      width: calc(100% + 2.2rem);
      margin: -1.1rem -1.1rem 0;
    }
    h2 {
      font-size: 1.4rem;
    }
    .actions :global(.kb-button.primary) {
      min-height: 3rem;
      padding-inline: 1.4rem;
      font-size: 1rem;
    }
  }
</style>
