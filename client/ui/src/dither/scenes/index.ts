import { computer } from "./computer";
import { desk } from "./desk";
import { doorway } from "./doorway";
import { horizon } from "./horizon";
import { machine } from "./machine";
import { pointer } from "./pointer";
import type { SceneBuilder } from "./types";

export const SCENES = {
  desk,
  doorway,
  pointer,
  horizon,
  machine,
  laptop: computer("laptop"),
  desktop: computer("desktop"),
  "all-in-one": computer("all-in-one"),
  mini: computer("mini"),
  studio: computer("studio"),
} satisfies Record<string, SceneBuilder>;

export type DitherScene = keyof typeof SCENES;
