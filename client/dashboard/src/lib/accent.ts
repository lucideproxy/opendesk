type Color = readonly [red: number, green: number, blue: number];

const BLACK: Color = [0, 0, 0];
const WHITE: Color = [255, 255, 255];
const PAGE = parse("#08070c");
const CARD = parse("#121018");
const TEXT_CONTRAST = 4.5;
const BUTTON_CONTRAST = 2.5;

function parse(hex: string): Color {
  const value = Number.parseInt(hex.slice(1), 16);
  return [(value >> 16) & 255, (value >> 8) & 255, value & 255];
}

function format(color: Color): string {
  return `#${color.map((channel) => channel.toString(16).padStart(2, "0")).join("")}`;
}

function mix([red, green, blue]: Color, toward: Color, amount: number): Color {
  const blend = (from: number, to: number) => Math.round(from + (to - from) * amount);
  return [blend(red, toward[0]), blend(green, toward[1]), blend(blue, toward[2])];
}

function luminance(color: Color): number {
  const [red, green, blue] = color.map((channel) => {
    const share = channel / 255;
    return share <= 0.04045 ? share / 12.92 : ((share + 0.055) / 1.055) ** 2.4;
  }) as unknown as Color;
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrast(one: Color, other: Color): number {
  const [first, second] = [luminance(one) + 0.05, luminance(other) + 0.05];
  return Math.max(first, second) / Math.min(first, second);
}

function lightenUntil(color: Color, surface: Color, wanted: number): Color {
  let lighter = color;
  for (let step = 1; contrast(lighter, surface) < wanted; step += 1) {
    lighter = mix(color, WHITE, step / 20);
  }
  return lighter;
}

export function accentVariables(accent: string): Record<string, string> {
  const chosen = parse(accent);
  const primary = lightenUntil(chosen, CARD, BUTTON_CONTRAST);
  const onPrimary = contrast(WHITE, primary) >= TEXT_CONTRAST ? WHITE : BLACK;
  const brand = lightenUntil(chosen, PAGE, TEXT_CONTRAST);
  const deep = mix(brand, BLACK, 0.35);
  const variables = {
    "--primary": primary,
    "--primary-foreground": onPrimary,
    "--brand": brand,
    "--ring": brand,
    "--brand-deep": deep,
    "--dither-1": mix(brand, BLACK, 0.8),
    "--dither-2": mix(brand, BLACK, 0.6),
    "--dither-3": deep,
    "--dither-4": mix(brand, BLACK, 0.15),
    "--dither-5": brand,
    "--dither-6": mix(brand, WHITE, 0.55),
    "--dither-7": mix(brand, WHITE, 0.92),
  };
  return Object.fromEntries(
    Object.entries(variables).map(([name, color]) => [name, format(color)]),
  );
}
