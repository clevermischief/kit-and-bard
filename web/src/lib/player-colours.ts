import { m } from "./paraglide/messages.js";

export const SHELL_COLOURS = [
  "white",
  "sage",
  "blue",
  "orange",
  "purple",
  "pink",
  "red",
  "green",
  "yellow",
  "charcoal",
] as const;
type ShellColour = (typeof SHELL_COLOURS)[number];

const labels: Record<ShellColour, () => string> = {
  sage: m.shell_sage,
  blue: m.shell_blue,
  orange: m.shell_orange,
  purple: m.shell_purple,
  pink: m.shell_pink,
  red: m.shell_red,
  green: m.shell_green,
  yellow: m.shell_yellow,
  white: m.shell_white,
  charcoal: m.shell_charcoal,
};

export function decodeShellColour(value: unknown = "white"): ShellColour {
  if (value === "") return "white";
  const colour = SHELL_COLOURS.find((colour) => colour === value);
  if (colour === undefined) throw new Error("invalid_response");
  return colour;
}

export function shellLabel(colour: string): string {
  return labels[decodeShellColour(colour)]();
}

export function shellPaint(colour: string): string {
  const selected = decodeShellColour(colour);
  return `var(--shell-${selected})`;
}
