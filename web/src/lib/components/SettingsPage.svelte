<script lang="ts">
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import type { Boot } from "../boot";
  import type { SetupSession } from "../app-session";
  import { go, here, settingsSection, type SettingsSection } from "../navigation";
  import type { Theme } from "../theme";
  import PageHeader from "./PageHeader.svelte";
  import ThemePicker from "./ThemePicker.svelte";
  import TextSizePicker from "./TextSizePicker.svelte";
  import SetupPanel from "./SetupPanel.svelte";
  import Button from "./Button.svelte";
  import ListRow from "./ListRow.svelte";
  import Notice from "./Notice.svelte";
  import InstallCard from "./InstallCard.svelte";

  // A short list first; each row opens its own page (/settings/<name>), so no page is a
  // long scroll of folded panels. Until an account is linked, or before an administrator signs
  // in, the account setup shows on the list itself so it stays the first real step.
  let {
    boot,
    players,
    studio = false,
    accessible,
    linked,
    studioLinked = false,
    mode,
    active,
    theme,
    ontheme,
    onstate,
    onstatus,
    onguide,
    recheck = 0,
  }: {
    boot: Boot;
    players: boolean;
    studio?: boolean;
    accessible: boolean;
    linked: boolean;
    studioLinked?: boolean;
    mode: string;
    active: boolean;
    recheck?: number;
    theme: Theme;
    ontheme: (theme: Theme) => void;
    onstate: (session: SetupSession) => void;
    onstatus: () => void;
    onguide: () => void;
  } = $props();

  let requested = $state<SettingsSection | null>(settingsSection(here()));
  // Show sign-in on every Settings address until this browser has access.
  const section = $derived(accessible ? requested : null);
  const inline = $derived(!accessible || (players && !linked));
  const household = $derived(players && accessible && linked);
  const accountBadge = $derived(
    players
      ? studio && !studioLinked
        ? m.settings_studio_not_connected()
        : m.settings_connected()
      : studioLinked
        ? m.settings_connected()
        : m.settings_not_connected(),
  );
  const accountTone = $derived<"ok" | "warn">(
    players ? (studio && !studioLinked ? "warn" : "ok") : studioLinked ? "ok" : "warn",
  );
  const shown = $derived(
    section === "account" || (section === null && inline) ? "account" : section,
  );
  const titles: Record<SettingsSection, () => string> = {
    household: m.settings_row_household,
    players: m.settings_row_players,
    keys: m.settings_row_keys,
    commands: m.settings_row_commands,
    alerts: m.settings_row_alerts,
    account: m.settings_row_account,
    server: m.settings_row_server,
    privacy: m.settings_row_privacy,
    data: m.settings_row_data,
    files: m.media_settings_title,
    services: m.settings_row_services,
    language: m.settings_row_language,
  };

  function open(next: SettingsSection | null) {
    go(next ? `/settings/${next}` : "/settings");
    window.scrollTo(0, 0);
  }

  // The nav bar changes the address without a popstate, so the page is read again whenever
  // Settings is shown; while hidden, its pages are not mounted (they hold player streams).
  $effect(() => {
    if (active) requested = settingsSection(here());
  });

  onMount(() => {
    const read = () => {
      requested = settingsSection(here());
    };
    window.addEventListener("popstate", read);
    return () => window.removeEventListener("popstate", read);
  });
</script>

{#snippet appearance()}
  <section class="group" aria-labelledby="appearance-heading">
    <h3 id="appearance-heading">{m.settings_appearance()}</h3>
    <ThemePicker {theme} onchange={ontheme} />
    <p class="hint">{m.settings_appearance_help()}</p>
    <h4 id="text-size-heading">{m.settings_text_size()}</h4>
    <TextSizePicker />
    <p class="hint">{m.settings_text_size_help()}</p>
  </section>
{/snippet}

<div class="settings">
  {#if section}
    <div class="back">
      <Button
        variant="quiet"
        icon="previous"
        label={m.settings_back()}
        onclick={() => open(null)}
      />
    </div>
    <PageHeader id="settings-heading" title={titles[section]()} />
  {:else}
    <PageHeader id="settings-heading" title={m.nav_settings()} />
    <!-- With nothing connected yet, connecting comes first and how the page looks after it. -->
    {#if !inline}{@render appearance()}{/if}
  {/if}

  <div class="group" hidden={shown !== "account"}>
    <SetupPanel showingAccount={active && shown === "account"} {players} {onstate} {recheck} />
  </div>
  {#if section === null && inline && mode !== ""}{@render appearance()}{/if}

  {#if !active}
    <!-- Hidden behind another page: nothing below is mounted. -->
  {:else if section === null && accessible}
    <nav class="rows" aria-label={m.settings_pages()}>
      {#if household}
        <ListRow
          icon="speaker"
          title={m.settings_row_players()}
          help={m.settings_row_players_help()}
          onclick={() => open("players")}
        />
        <ListRow
          icon="heart"
          title={m.settings_row_household()}
          help={m.settings_row_household_help()}
          onclick={() => open("household")}
        />
        <ListRow
          icon="play"
          title={m.settings_row_keys()}
          help={m.settings_row_keys_help()}
          onclick={() => open("keys")}
        />
        <ListRow
          icon="status"
          title={m.settings_row_commands()}
          help={m.settings_row_commands_help()}
          onclick={() => open("commands")}
        />
        <ListRow
          icon="bell"
          title={m.settings_row_alerts()}
          help={m.settings_row_alerts_help()}
          onclick={() => open("alerts")}
        />
      {/if}
      {#if !inline}
        <ListRow
          icon="link"
          title={m.settings_row_account()}
          help={players ? m.settings_row_account_help() : m.settings_row_account_studio_help()}
          badge={accountBadge}
          tone={accountTone}
          onclick={() => open("account")}
        />
      {/if}
      <ListRow
        icon="download"
        title={m.settings_row_server()}
        help={players ? m.settings_row_server_help() : m.settings_row_server_studio_help()}
        onclick={() => open("server")}
      />
      <ListRow
        icon="info"
        title={m.settings_row_privacy()}
        help={m.settings_row_privacy_help()}
        onclick={() => open("privacy")}
      />
      <ListRow
        icon="alert"
        title={m.settings_row_data()}
        help={players ? m.settings_row_data_help() : m.settings_row_data_studio_help()}
        onclick={() => open("data")}
      />
      {#if studio}<ListRow
          icon="download"
          title={m.media_settings_title()}
          help={m.media_settings_row_help()}
          onclick={() => open("files")}
        />{/if}
      {#if studio}<ListRow
          icon="link"
          title={m.settings_row_services()}
          help={m.settings_row_services_help()}
          onclick={() => open("services")}
        />{/if}
      <ListRow
        icon="info"
        title={m.settings_row_language()}
        help={m.settings_row_language_help()}
        onclick={() => open("language")}
      />
      {#if players}
        <ListRow
          icon="status"
          title={m.settings_status_link()}
          help={m.settings_status_help()}
          onclick={onstatus}
        />
      {/if}
      {#if players || studio}
        <ListRow
          icon="sparkle"
          title={m.guide_open()}
          help={m.guide_open_help()}
          onclick={onguide}
        />
      {/if}
    </nav>
    <InstallCard />
    {#if mode === "none"}<Notice tone="warn">
        {players ? m.no_auth_notice() : m.studio_access_notice()}
      </Notice>{/if}
  {:else if section === "files" && accessible && studio}
    {#await import("./StudioFilesSettings.svelte") then { default: StudioFilesSettings }}<StudioFilesSettings
      />{/await}
  {:else if section === "services" && accessible && studio}
    {#await import("./ConnectedServicesPanel.svelte") then { default: ConnectedServicesPanel }}<ConnectedServicesPanel
      />{/await}
  {:else if section === "language" && accessible}
    {#await import("./LanguageSettings.svelte") then { default: LanguageSettings }}<LanguageSettings
      />{/await}
  {:else if section === "players" && household}
    {#await import("./PlayerPreferences.svelte") then { default: PlayerPreferences }}<PlayerPreferences
        available={linked}
        expanded
      />{/await}
    {#await import("./PlayerSettingsLinks.svelte") then { default: PlayerSettingsLinks }}<PlayerSettingsLinks
        available={linked}
      />{/await}
  {:else if section === "household" && household}
    {#await import("./ListenersPanel.svelte") then { default: ListenersPanel }}<ListenersPanel
        available={linked}
        expanded
      />{/await}
    {#await import("./FamilyLibrarySettings.svelte") then { default: FamilyLibrarySettings }}<FamilyLibrarySettings
      />{/await}
    {#await import("./HouseholdTimezone.svelte") then { default: HouseholdTimezone }}<HouseholdTimezone
        available={linked}
        expanded
      />{/await}
    {#await import("./HouseholdAway.svelte") then { default: HouseholdAway }}<HouseholdAway
        expanded
      />{/await}
  {:else if section === "keys" && household}
    {#await import("./ApiKeysPanel.svelte") then { default: ApiKeysPanel }}<ApiKeysPanel
        available={linked}
      />{/await}
  {:else if section === "commands" && household}
    <section class="panel" aria-label={m.settings_row_commands()}>
      {#await import("./CommandLog.svelte") then { default: CommandLog }}<CommandLog />{/await}
    </section>
  {:else if section === "alerts" && household}
    {#await import("./NotificationsPanel.svelte") then { default: NotificationsPanel }}<NotificationsPanel
        available={linked}
        expanded
      />{/await}
  {:else if section === "server" && accessible}
    <section class="panel server-settings" aria-label={m.settings_row_server()}>
      {#if players}{#await import("./HistoryRetention.svelte") then { default: HistoryRetention }}<HistoryRetention
          />{/await}{#await import("./TotalsRetention.svelte") then { default: TotalsRetention }}<TotalsRetention
          />{/await}{/if}
      {#if players}{#await import("./BatterySettings.svelte") then { default: BatterySettings }}<BatterySettings
          />{/await}{/if}
      {#await import("./InstanceExport.svelte") then { default: InstanceExport }}<InstanceExport
          active={active && section === "server"}
        />{/await}
    </section>
    {#await import("./BackupPanel.svelte") then { default: BackupPanel }}<BackupPanel
        expanded
      />{/await}
    {#await import("./CheckinCard.svelte") then { default: CheckinCard }}<CheckinCard />{/await}
    <div class="server-links">
      <Button
        variant="secondary"
        icon="info"
        label={m.settings_row_privacy()}
        onclick={() => open("privacy")}
      />
      <Button
        variant="secondary"
        icon="alert"
        label={m.settings_row_data()}
        onclick={() => open("data")}
      />
    </div>
    {#await import("./SupportSummary.svelte") then { default: SupportSummary }}<SupportSummary
      />{/await}
    {#await import("./AboutCard.svelte") then { default: AboutCard }}<AboutCard {boot} />{/await}
  {:else if section === "privacy" && accessible}
    {#await import("./PrivacyPage.svelte") then { default: PrivacyPage }}<PrivacyPage
        {players}
        {studio}
      />{/await}
  {:else if section === "data" && accessible}
    {#await import("./DataManagementPage.svelte") then { default: DataManagementPage }}<DataManagementPage
        {players}
        {studio}
        {linked}
        {studioLinked}
      />{/await}
  {:else if section && section !== "account"}
    <p class="hint">{m.settings_section_unavailable()}</p>
  {/if}
</div>

<style>
  .settings {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 1.25rem;
    max-width: 56rem;
  }
  .settings > :global(.page-header) {
    margin-bottom: 0;
  }
  .back {
    margin-block-end: -0.75rem;
  }
  .group {
    display: grid;
    gap: 0.75rem;
  }
  .group[hidden] {
    display: none;
  }
  .rows {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--space-2);
  }
  .panel {
    display: grid;
    gap: 1.25rem;
    padding: 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1.1rem;
    font-weight: 700;
  }
  h4 {
    margin-top: 0.5rem;
    font-weight: 650;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.875rem;
  }
  .server-links {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
  }
</style>
