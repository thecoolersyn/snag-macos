import { useStore } from "./store";

// The backend declares its OS in Bootstrap. Everything platform-facing in the
// UI reads this single flag instead of guessing from navigator.userAgent.
export function isMac(): boolean {
  return useStore.getState().boot?.platform?.os === "darwin";
}

// Per-process audio capture was added in Windows 11 (build 22000).
export function supportsPerProcessAudio(): boolean {
	if (isMac()) return false;
	const version = useStore.getState().boot?.platform?.version ?? "";
	const build = version.match(/10\.0\.(\d+)/);
	return build ? Number(build[1]) >= 22000 : false;
}

export function platformName(): string {
  return isMac() ? "macOS" : "Windows";
}

export function trashLabel(): string {
  return isMac() ? "Trash" : "recycle bin";
}

export function pasteKeys(): string {
  return isMac() ? "⌘V" : "Ctrl+V";
}

export function modKey(): string {
  return isMac() ? "⌘" : "Ctrl";
}

export function separator(): string {
  return isMac() ? "/" : "\\";
}

const macModifiers: Record<string, string> = {
  cmd: "⌘",
  option: "⌥",
  alt: "⌥",
  ctrl: "⌃",
  control: "⌃",
  shift: "⇧",
  super: "⌘",
};

/** Human label for a Wails accelerator string. */
export function keyLabel(keys: string): string {
  if (!keys) return "Not set";
  return keys
    .split("+")
    .map((k) => (isMac() ? macModifiers[k.toLowerCase()] ?? k : k))
    .join(isMac() ? "" : "+");
}

/** GPU driver names shown in settings/about. */
export function gpuLabel(name: string): string {
  if (!isMac()) return name;
  if (name.includes("videotoolbox")) return "VideoToolbox / Apple GPU";
  return "Apple GPU";
}
