import type { Scene } from "../dither.ts";
import { desk } from "./desk.ts";
import { download } from "./download.ts";
import { field } from "./field.ts";
import { phone } from "./phone.ts";

export const SCENES: Record<string, Scene> = {
  download,
  "desk-wide": desk({ width: 720, height: 265, screen: { width: 320, height: 168, top: 44 } }),
  "desk-medium": desk({ width: 400, height: 265, screen: { width: 240, height: 168, top: 44 } }),
  "desk-narrow": desk({ width: 260, height: 233, screen: { width: 110, height: 144, top: 40 } }),
  phone: phone({ width: 240, height: 130, screen: { width: 82, height: 150, top: 10 } }),
  "closed-door": field({ width: 800, height: 160, doors: [{ at: 0.5, open: false }] }),
};
