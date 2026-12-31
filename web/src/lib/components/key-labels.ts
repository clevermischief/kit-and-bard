// Words for API key presets and permissions, and for command log entries.
import type { Permission, Preset } from "../api-keys";
import { m } from "../paraglide/messages.js";

export const presetLabels: Record<Preset, () => string> = {
  jukebox: m.keys_preset_jukebox,
  speaker_bridge: m.keys_preset_speaker_bridge,
  automation: m.keys_preset_automation,
  read_only: m.keys_preset_read_only,
  custom: m.keys_preset_custom,
};

export const presetHelp: Record<Preset, () => string> = {
  jukebox: m.keys_preset_jukebox_help,
  speaker_bridge: m.keys_preset_speaker_bridge_help,
  automation: m.keys_preset_automation_help,
  read_only: m.keys_preset_read_only_help,
  custom: m.keys_preset_custom_help,
};

export const permissionLabels: Record<Permission, () => string> = {
  "players.read": m.keys_perm_players_read,
  "cards.read": m.keys_perm_cards_read,
  "people.read": m.keys_perm_people_read,
  "battery.read": m.keys_perm_battery_read,
  "routines.read": m.keys_perm_routines_read,
  play: m.keys_perm_play,
  chapter: m.keys_perm_chapter,
  restart: m.jukebox_control_restart,
  pause: m.keys_perm_pause,
  stop: m.jukebox_control_stop,
  skip: m.keys_perm_skip,
  volume: m.keys_perm_volume,
  pause_all: m.keys_perm_pause_all,
  sleep_timer: m.keys_perm_sleep_timer,
  night_light: m.keys_perm_night_light,
  "routines.run": m.keys_perm_routines_run,
  "page.jukebox": m.keys_perm_page_jukebox,
};

export const groupLabels = {
  read: m.keys_group_read,
  play: m.keys_group_play,
  extras: m.keys_group_extras,
  pages: m.keys_group_pages,
};

export const actionLabels: Record<string, () => string> = {
  card_start: m.commands_action_play,
  play: m.commands_action_play,
  play_stream: m.commands_action_play_stream,
  card_navigate: m.commands_action_skip,
  previous: m.jukebox_action_previous,
  next: m.jukebox_action_next,
  restart: m.jukebox_control_restart,
  pause: m.jukebox_action_pause,
  resume: m.jukebox_action_resume,
  stop: m.jukebox_control_stop,
  volume_up: m.jukebox_action_volume_up,
  volume_down: m.jukebox_action_volume_down,
  volume_set: m.commands_action_volume_set,
  sleep_timer: m.keys_perm_sleep_timer,
  night_light: m.keys_perm_night_light,
  refresh: m.commands_action_refresh,
  settings: m.commands_action_settings,
  // Commands to a connected service's title on the player.
  session_skip: m.commands_action_session_skip,
  session_rate: m.commands_action_session_rate,
  session_previous: m.commands_action_session_chapter,
  session_next: m.commands_action_session_chapter,
  session_play: m.jukebox_action_resume,
  session_pause: m.jukebox_action_pause,
};

export const viaLabels: Record<string, () => string> = {
  player_controls: m.commands_via_players,
  player_navigation: m.commands_via_players,
  pause_all: m.keys_perm_pause_all,
  shortcut: m.commands_via_shortcut,
  bookmark: m.commands_via_bookmark,
  library: m.commands_via_library,
  player_settings: m.commands_via_player_settings,
  routines: m.commands_via_routines,
  routine: m.commands_via_routines,
  studio: m.commands_via_studio,
  dashboard: m.commands_via_dashboard,
  jukebox: m.commands_via_jukebox,
  herald: m.commands_via_herald,
  stream_limit: m.commands_via_stream_limit,
};
