import { m } from "./paraglide/messages.js";

// A preset's name, or the card's title when the sound is a library card.
export function soundLabel(id: string, titles: ReadonlyMap<string, string> = new Map()): string {
  switch (id) {
    case "4OD25":
      return m.hw_sound_jake();
    case "b0Teo":
      return m.hw_sound_radio();
    case "5IUN7":
      return m.hw_sound_surf();
    case "5WsQg":
      return m.hw_sound_fanfare();
    case "5rJ03":
      return m.hw_sound_sleep();
    case "hCIKn":
      return m.hw_sound_harp();
    case "2QnKe":
      return m.hw_sound_school();
    case "j07m0":
      return m.hw_sound_bed();
    default:
      return titles.get(id) || m.hw_sound_card({ id });
  }
}

export function dayLabels(): string[] {
  return [
    m.hw_monday(),
    m.hw_tuesday(),
    m.hw_wednesday(),
    m.hw_thursday(),
    m.hw_friday(),
    m.hw_saturday(),
    m.hw_sunday(),
  ];
}
