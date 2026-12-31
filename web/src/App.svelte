<script lang="ts">
  import { onMount } from "svelte";
  import { MediaQuery } from "svelte/reactivity";
  import { m } from "./lib/paraglide/messages.js";
  import type { Boot } from "./lib/boot";
  import AppNav from "./lib/components/AppNav.svelte";
  import BrandWordmark from "./lib/components/BrandWordmark.svelte";
  import Icon from "./lib/components/Icon.svelte";
  import ThemeToggle from "./lib/components/ThemeToggle.svelte";
  import SettingsPage from "./lib/components/SettingsPage.svelte";
  import { setReconnect, type SetupSession } from "./lib/app-session";
  import { initialGuide, readMemory, writeMemory } from "./lib/setup-wizard";
  import {
    STUDIO_TABS,
    go,
    here,
    inAppLink,
    pathForTab,
    moduleTab,
    playerFromPath,
    tabFromPath,
    type AppTab,
  } from "./lib/navigation";
  import { chooseTheme, loadTheme, type Theme } from "./lib/theme";

  import ConnectionChip from "./lib/components/ConnectionChip.svelte";
  import ConnectionBanner from "./lib/components/ConnectionBanner.svelte";
  import { ConnectionMonitor } from "./lib/connection-monitor.svelte";
  import { setConnection } from "./lib/connection-text";
  import { InstallHelper, setInstall } from "./lib/install.svelte";

  let { boot }: { boot: Boot } = $props();
  // Connection notices on every main page: one monitor, shared with the Players page's stream.
  const connection = new ConnectionMonitor({
    onSignInRequired() {
      // Confirm against the current cookie. A poll can finish after a new login.
      if (accessible && mode === "admin") recheck++;
    },
  });
  setConnection(connection);
  onMount(() => connection.start());
  // The browser may offer installing before Settings opens, so the offer is kept from the start.
  const install = new InstallHelper();
  setInstall(install);
  onMount(() => install.start());
  const playersEnabled = $derived(boot.modules.includes("players"));
  const studioEnabled = $derived(boot.modules.includes("studio"));
  let accessible = $state(false);
  let linked = $state(false);
  let studioLinked = $state(false);
  let mode = $state("");
  let tab = $state<AppTab>("settings");
  // The player whose own page is open, or "" for all the players.
  let player = $state(playerFromPath(here()));
  // Which product the page belongs to follows the page; nothing to pick by hand.
  const workspace = $derived(STUDIO_TABS.includes(tab) ? "studio" : "players");
  const name = m.app_name().split(" & ");
  // The name in the header leads to the everyday page of whichever product is on.
  const home = $derived(
    pathForTab(playersEnabled ? "players" : studioEnabled ? "studio" : "settings"),
  );
  let initialized = $state(false);
  let theme = $state<Theme>(loadTheme(globalThis.localStorage));
  const systemDark = new MediaQuery("(prefers-color-scheme: dark)");
  const palette = $derived(theme === "system" ? (systemDark.current ? "dark" : "light") : theme);
  // The first-run setup guide covers the page until it is finished or put off.
  let guide = $state(false);
  let guideChecked = false;
  let recheck = $state(0); // the guide may have linked the account: Settings reads it again

  let setup = $state<SetupSession["setup"]>(null);
  let showingAccount = $state(false);
  setReconnect({
    get setup() {
      return accessible ? setup : null;
    },
    refresh() {
      recheck++;
      void connection.refresh();
    },
  });

  function openGuide() {
    writeMemory(globalThis.localStorage, "started");
    guide = true;
    window.scrollTo(0, 0);
  }

  function closeGuide(finished: boolean) {
    writeMemory(globalThis.localStorage, finished ? "done" : "later");
    guide = false;
    recheck++;
    if (finished && playersEnabled && linked) showTab("players");
    else if (finished && !playersEnabled && studioEnabled && studioLinked) showTab("studio");
    else showTab("settings");
  }

  function setTheme(next: Theme) {
    theme = next;
    chooseTheme(document, globalThis.localStorage, next);
  }

  function showTab(next: AppTab, replace = false) {
    if (!replace) guide = false;
    tab = next;
    const address = here();
    // Keeps what the page shows, after "?" or on a player's page; choosing Players in the
    // bar from a player's page goes back to all the players.
    if (tabFromPath(address) === next && (replace || !playerFromPath(address))) {
      player = playerFromPath(address);
      return;
    }
    player = "";
    const path = pathForTab(next);
    if (replace) history.replaceState(history.state, "", path);
    else history.pushState(null, "", path);
  }

  // The gear always opens the Settings list, also from one of its own pages.
  function openSettings() {
    guide = false;
    tab = "settings";
    go("/settings");
  }

  function readRoute() {
    if (!initialized) return;
    const next = moduleTab(here(), playersEnabled, studioEnabled, linked, accessible);
    showTab(next, true);
  }

  // A link to one of the app's own pages changes the address without loading the page again.
  function followLink(event: MouseEvent) {
    const link = event.target instanceof Element ? event.target.closest("a") : null;
    if (!link || !inAppLink(event, link)) return;
    event.preventDefault();
    go(link.pathname + link.search);
  }

  onMount(() => {
    window.addEventListener("popstate", readRoute);
    document.addEventListener("click", followLink);
    return () => {
      window.removeEventListener("popstate", readRoute);
      document.removeEventListener("click", followLink);
    };
  });

  function setAccess(allowed: boolean) {
    if (!allowed) guide = false;
    accessible = allowed;
  }

  function sessionChanged(session: SetupSession) {
    const connected = session.account === "ok";
    studioLinked = session.studio === "ok";
    setAccess(session.accessible);
    setup = session.setup;
    mode = session.setup?.auth_mode ?? "";
    showingAccount =
      session.showingAccount &&
      (session.account === "needs_sign_in" || session.studio === "needs_sign_in");
    if (!session.loading) {
      if (!initialized) {
        const next = moduleTab(here(), playersEnabled, studioEnabled, connected, accessible);
        showTab(next, true);
      } else if (!accessible || (workspace === "players" && linked !== connected)) {
        showTab(moduleTab("", playersEnabled, studioEnabled, connected, accessible), true);
      }
      initialized = true;
      // Decided once, when access is known: after an administrator signs in, too.
      if (!guideChecked && accessible && session.account) {
        guideChecked = true;
        const action = initialGuide(readMemory(globalThis.localStorage), {
          ...session,
          players: playersEnabled,
          studioEnabled,
        });
        if (action === "open") openGuide();
        if (action === "later") writeMemory(globalThis.localStorage, "later");
      }
    }
    linked = connected;
  }
</script>

<svelte:head>
  <link
    rel="manifest"
    href={palette === "light" ? "/manifest.json" : `/${palette}/manifest.json`}
  />
</svelte:head>

<header class="app-header">
  <!-- Kit & Bard header cameo mark and theme-aware vector wordmark. -->
  <h1 class="brand">
    <a href={home} aria-label={m.app_name()}>
      <img src="/mark-header.svg" alt="" width="36" height="36" />
      {#if name.length === 2}<BrandWordmark />{:else}<span class="wordmark" aria-hidden="true">
          {m.app_name()}
        </span>{/if}
    </a>
  </h1>
  <AppNav
    {tab}
    players={playersEnabled}
    studio={studioEnabled}
    {accessible}
    onselect={(next) => showTab(next)}
  />
  <div class="header-tools">
    <ConnectionChip
      monitor={connection}
      onopen={playersEnabled && accessible ? () => showTab("status") : undefined}
    />
    <ThemeToggle {theme} onchange={setTheme} />
    <button
      class="settings-button"
      class:chosen={tab === "settings" || tab === "status"}
      aria-current={tab === "settings" || tab === "status" ? "page" : undefined}
      aria-label={m.nav_settings()}
      title={m.nav_settings()}
      onclick={openSettings}
    >
      <Icon name="settings" size="1.35rem" />
    </button>
  </div>
</header>

<main class="app-main" data-version={boot.version}>
  {#if guide}{#await import("./lib/components/SetupWizard.svelte") then { default: SetupWizard }}<SetupWizard
        onclose={closeGuide}
      />{/await}{/if}
  <!-- The Status page shows the same notice as its verdict, with steps to try. -->
  {#if !guide && !(showingAccount && connection.notice?.kind === "sign_in") && !(tab === "status" && playersEnabled && accessible)}<ConnectionBanner
      monitor={connection}
      details={playersEnabled && accessible}
    />{/if}
  <div hidden={guide || tab !== "settings" || (!initialized && tabFromPath(here()) !== "settings")}>
    <SettingsPage
      {boot}
      players={playersEnabled}
      studio={studioEnabled}
      {accessible}
      {linked}
      {studioLinked}
      {mode}
      active={tab === "settings"}
      {theme}
      ontheme={setTheme}
      onstate={sessionChanged}
      onstatus={() => showTab("status")}
      onguide={openGuide}
      {recheck}
    />
  </div>
  {#if playersEnabled && accessible && workspace === "players"}<div
      hidden={guide || tab !== "players"}
    >
      {#await import("./lib/components/PlayerDashboard.svelte") then { default: PlayerDashboard }}<PlayerDashboard
          {player}
          active={!guide && tab === "players"}
        />{/await}
    </div>{/if}
  {#if playersEnabled && accessible && !guide && tab === "library"}{#await import("./lib/components/LibraryDashboard.svelte") then { default: LibraryDashboard }}<LibraryDashboard
      />{/await}{/if}
  {#if playersEnabled && accessible && !guide && tab === "routines"}{#await import("./lib/components/RoutinesDashboard.svelte") then { default: RoutinesDashboard }}<RoutinesDashboard
      />{/await}{/if}
  {#if playersEnabled && accessible && !guide && tab === "activity"}{#await import("./lib/components/HistoryDashboard.svelte") then { default: HistoryDashboard }}<HistoryDashboard
      />{/await}{/if}
  {#if playersEnabled && accessible && !guide && tab === "status"}{#await import("./lib/components/SystemDashboard.svelte") then { default: SystemDashboard }}<SystemDashboard
        {boot}
        monitor={connection}
        onback={() => showTab("settings")}
      />{/await}{/if}
  {#if studioEnabled && accessible && !guide && tab === "studio"}{#await import("./lib/components/StudioDashboard.svelte") then { default: StudioDashboard }}<StudioDashboard
        {studioLinked}
      />{/await}{/if}
  {#if studioEnabled && accessible && !guide && tab === "pixel"}{#await import("./lib/components/PixelLabPage.svelte") then { default: PixelLabPage }}<PixelLabPage
      />{/await}{/if}
</main>

<style>
  .app-header {
    position: sticky;
    top: 0;
    z-index: 10;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem 1rem;
    border-bottom: 1px solid var(--border-subtle);
    background: var(--bg-surface);
    padding: max(0.6rem, env(safe-area-inset-top))
      max(1rem, env(safe-area-inset-right), calc((100vw - 1440px) / 2)) 0.6rem
      max(1rem, env(safe-area-inset-left), calc((100vw - 1440px) / 2));
  }
  .brand {
    font-family: var(--font-heading);
    font-size: 1.3rem;
    font-weight: 800;
    letter-spacing: -0.035em;
    line-height: 1;
  }
  .brand a {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    min-height: var(--hit-target);
    border-radius: var(--radius-md);
    color: var(--text-primary);
    text-decoration: none;
  }
  .brand img {
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 50%;
    box-shadow: var(--shadow-raised);
  }
  .wordmark {
    display: flex;
    align-items: baseline;
    gap: 0.28em;
    white-space: nowrap;
  }
  .header-tools {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .settings-button {
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border-radius: 999px;
    color: var(--text-secondary);
    background: var(--bg-surface-raised);
  }
  .settings-button.chosen {
    color: var(--accent-kit);
    box-shadow: inset 0 0 0 2px var(--accent-kit);
  }
  .app-main {
    max-width: 1440px;
    margin: auto;
    padding: 1.5rem max(1.5rem, env(safe-area-inset-right)) 2.5rem
      max(1.5rem, env(safe-area-inset-left));
  }
  @media (max-width: 639px) {
    .app-header {
      position: static;
    }
    .app-main {
      padding: 1rem max(1rem, env(safe-area-inset-right))
        calc(var(--bottom-nav-height) + env(safe-area-inset-bottom) + 1.5rem)
        max(1rem, env(safe-area-inset-left));
    }
  }
</style>
