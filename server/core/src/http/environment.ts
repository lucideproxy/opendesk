import type { Actor } from "../store/actor.ts";

export type AppEnvironment = { Variables: { address: string } };
export type ActorEnvironment = { Variables: { address: string; actor: Actor } };
export type UserEnvironment = {
  Variables: { address: string; userId: string; sessionId: string };
};
