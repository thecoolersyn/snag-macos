// Single source of truth for the Discord upload limits shown across the UI.
export const DISCORD_FREE_MB = 20;
export const DISCORD_NITRO_BASIC_MB = 50;
export const DISCORD_NITRO_MB = 1024;

export function discordHint(mb: number): string | undefined {
  if (mb === DISCORD_FREE_MB) return "Discord free upload limit";
  if (mb === DISCORD_NITRO_BASIC_MB) return "Discord Nitro Basic";
  if (mb === DISCORD_NITRO_MB) return "Discord Nitro";
  return undefined;
}
