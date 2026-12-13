/** AI Panel promo palette: near-black, indigo → violet → pink accent (matches the console and the README badges). */
export const colors = {
  bg: "#06060c",
  panel: "rgba(255,255,255,0.045)",
  panelBorder: "rgba(255,255,255,0.11)",
  text: "#f8fafc",
  muted: "#9aa4b8",
  dim: "#5d6577",
  indigo: "#6366f1",
  violet: "#a855f7",
  pink: "#ec4899",
  cyan: "#22d3ee",
  ok: "#34d399",
  warn: "#fbbf24",
};

export const gradient = `linear-gradient(90deg, ${colors.indigo}, ${colors.violet} 55%, ${colors.pink})`;

export const fonts = {
  sans: '"Helvetica Neue", "SF Pro Display", Helvetica, Arial, "PingFang SC", "Noto Sans SC", sans-serif',
  mono: '"SF Mono", "JetBrains Mono", "IBM Plex Mono", Menlo, ui-monospace, monospace',
};

export const FPS = 30;
export const WIDTH = 1920;
export const HEIGHT = 1080;
