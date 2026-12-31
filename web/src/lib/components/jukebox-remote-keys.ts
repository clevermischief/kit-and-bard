import type { HeraldCommand } from "../api/types.gen";
import { m } from "../paraglide/messages.js";
import type { ControlAction } from "../player-controls";
import type { IconName } from "./Icon.svelte";

export interface RemoteKey {
  key: string;
  icon: IconName;
  label: string;
  request: HeraldCommand;
  control: string;
  rule: ControlAction;
  big?: boolean;
}

export function remoteKeys(playing: boolean, controls: Set<string>): RemoteKey[] {
  const all: RemoteKey[] = [
    {
      key: "previous",
      icon: "previous",
      label: m.jukebox_action_previous(),
      request: { action: "previous" },
      control: "skip",
      rule: "chapter_previous",
    },
    playing
      ? {
          key: "pause",
          icon: "pause",
          label: m.jukebox_action_pause(),
          request: { action: "pause" },
          control: "pause",
          rule: "pause",
          big: true,
        }
      : {
          key: "resume",
          icon: "play",
          label: m.jukebox_action_resume(),
          request: { action: "resume" },
          control: "pause",
          rule: "resume",
          big: true,
        },
    {
      key: "next",
      icon: "next",
      label: m.jukebox_action_next(),
      request: { action: "next" },
      control: "skip",
      rule: "chapter_next",
    },
    {
      key: "restart",
      icon: "refresh",
      label: m.jukebox_control_restart(),
      request: { action: "restart" },
      control: "restart",
      rule: "chapter_previous",
    },
    {
      key: "stop",
      icon: "stop",
      label: m.jukebox_control_stop(),
      request: { action: "stop" },
      control: "stop",
      rule: "stop",
    },
  ];
  return all.filter((k) => controls.has(k.control));
}
