import * as v from "valibot";

export const MachineId = v.pipe(v.string(), v.regex(/^[A-Za-z0-9_-]{16,64}$/));
const PublicKey = v.pipe(v.string(), v.regex(/^[A-Za-z0-9_-]{43}$/));

export const Credentials = v.object({ name: v.string(), password: v.string() });
export const PairRequest = v.object({ code: v.pipe(v.string(), v.maxLength(64)) });
export const GrantRequestBody = v.object({
  viewerKey: PublicKey,
  access: v.picklist(["view", "control"]),
});

export const Account = v.object({
  name: v.string(),
  plan: v.picklist(["paid", "free"]),
  didiDeskUrl: v.string(),
});
export const Machine = v.object({
  machineId: MachineId,
  hostKey: PublicKey,
  name: v.string(),
  platform: v.picklist(["macos", "windows", "linux"]),
});
export const Machines = v.array(Machine);
export const GrantResponse = v.object({ grant: v.string() });
export const Failure = v.object({ error: v.string() });

export type Account = v.InferOutput<typeof Account>;
export type Machine = v.InferOutput<typeof Machine>;
export type Access = v.InferOutput<typeof GrantRequestBody>["access"];
