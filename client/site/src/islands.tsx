import type { ComponentProps, ComponentType } from "react";
import { CopyButton } from "@dididesk/ui";
import { RouteDemo } from "./routes/route-demo.tsx";

const ISLANDS = {
  copy: CopyButton,
  routes: RouteDemo,
};

export type IslandName = keyof typeof ISLANDS;
export type IslandProps<Name extends IslandName> = ComponentProps<(typeof ISLANDS)[Name]>;

export function isIslandName(name: string | undefined): name is IslandName {
  return name !== undefined && Object.hasOwn(ISLANDS, name);
}

export function islandComponent(name: IslandName): ComponentType<object> {
  return ISLANDS[name] as ComponentType<object>;
}
