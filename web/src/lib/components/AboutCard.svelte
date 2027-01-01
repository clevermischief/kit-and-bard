<script lang="ts">
  import { formatVersionLine, type Boot } from "../boot";
  import { m } from "../paraglide/messages.js";

  let { boot }: { boot: Boot } = $props();

  const versions = $derived(
    formatVersionLine(boot, {
      app: m.app_name(),
      players: m.nav_players(),
      studio: m.nav_studio(),
    }),
  );
</script>

<section class="about-card" aria-labelledby="about-heading">
  <h3 id="about-heading">{m.about_heading()}</h3>
  <p class="versions">{versions}</p>
  <p class="license">{m.about_license({ license: boot.license })}</p>
  <p class="source">
    <a href={boot.source_url} target="_blank" rel="noopener noreferrer">
      {m.about_source_link()}
    </a>
  </p>
  <!-- All four files are part of this installation, so they open without the internet. -->
  <ul class="licenses">
    <li>
      <a href="/legal/license.txt" target="_blank" rel="noopener">
        {m.about_license_text()}
      </a>
    </li>
    <li>
      <a href="/legal/notice.txt" target="_blank" rel="noopener">
        {m.about_notice_text()}
      </a>
    </li>
    <li>
      <a href="/legal/third-party-server.txt" target="_blank" rel="noopener">
        {m.about_licenses_server()}
      </a>
    </li>
    <li>
      <a href="/legal/third-party-web.txt" target="_blank" rel="noopener">
        {m.about_licenses_web()}
      </a>
    </li>
  </ul>
</section>

<style>
  .about-card {
    display: grid;
    gap: 0.45rem;
    padding: 0.9rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }
  h3 {
    font-family: var(--font-heading);
    font-size: 1rem;
    font-weight: 700;
  }
  .versions {
    font-size: 0.9rem;
    font-weight: 600;
    color: var(--text-primary);
  }
  .license {
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
  .source,
  .licenses {
    font-size: 0.875rem;
  }
  .licenses {
    display: grid;
    list-style: none;
  }
  .source a,
  .licenses a {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    color: var(--text-primary);
    font-weight: 600;
    text-decoration: underline;
    text-decoration-color: var(--accent-kit);
    text-underline-offset: 0.2em;
  }
</style>
