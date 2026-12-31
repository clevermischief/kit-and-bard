<script lang="ts">
  // The page's look on this screen: System, Light, Dark or Nursery dim. The choice stays
  // on this screen; the parent's default and the address's ?theme= apply until one is made.
  import type { Theme } from "../theme";
  import { m } from "../paraglide/messages.js";
  import JukeboxDialog from "./JukeboxDialog.svelte";
  import ThemePicker from "./ThemePicker.svelte";

  let {
    theme,
    onchange,
    onclose,
  }: { theme: Theme; onchange: (theme: Theme) => void; onclose: () => void } = $props();
</script>

<JukeboxDialog title={m.theme_label()} {onclose}>
  <ThemePicker {theme} {onchange} />
</JukeboxDialog>
