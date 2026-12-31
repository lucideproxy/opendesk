import { Device as RegisteredDevice, Id, Machine, RelayAllowance } from "@opendesk/protocol";
import { array, type GenericSchema, type InferOutput, is, object, string, unknown } from "valibot";
import { connect, type Session } from "../connect.ts";
import type { Device, openDevice } from "../device/device.ts";
import { OpenDeskError } from "../errors.ts";
import { prepareHostSignIn, type PairedMachine } from "../pairing/claim-pairing.ts";
import type { ConnectOptions } from "../session/options.ts";
import { type AccountApi, type Call, NoContent, type RequestOptions } from "./api.ts";

const REGISTRATION_TIMEOUT_MS = 20_000;

export const AccountUser = object({ id: string(), name: string(), email: string() });
export type AccountUser = InferOutput<typeof AccountUser>;

export type AccountConnectOptions = Omit<
  ConnectOptions,
  "serverUrl" | "machineId" | "hostKey" | "getGrant"
>;

export type PendingComputer = {
  machine: Readonly<PairedMachine>;
  approve(): Promise<PairedMachine>;
};

export interface Account {
  readonly user: AccountUser;
  getRelayUsage(options?: RequestOptions): Promise<RelayAllowance>;
  listMachines(options?: RequestOptions): Promise<Machine[]>;
  renameMachine(machineId: string, name: string, options?: RequestOptions): Promise<Machine>;
  removeMachine(machineId: string, options?: RequestOptions): Promise<void>;
  endSessions(machineId: string, options?: RequestOptions): Promise<void>;
  registerBrowser(): Promise<Device>;
  previewComputer(fragment: string, options?: RequestOptions): Promise<PendingComputer>;
  connect(machine: Pick<Machine, "id" | "hostKey">, options: AccountConnectOptions): Session;
  signOut(options?: RequestOptions): Promise<void>;
}

function machinePath(machineId: string): string {
  if (!is(Id, machineId)) throw new OpenDeskError("invalid-options", "machineId is not valid");
  return `api/machines/${machineId}`;
}

export class SignedInAccount implements Account {
  private registration: Promise<Device> | null = null;
  private signedOut = false;

  constructor(
    readonly user: AccountUser,
    private readonly api: AccountApi,
    private readonly label: string,
    private readonly open: typeof openDevice,
  ) {}

  async getRelayUsage(options: RequestOptions = {}): Promise<RelayAllowance> {
    this.requireSignedIn();
    return this.request({ method: "GET", path: "api/usage", schema: RelayAllowance, options });
  }

  async listMachines(options: RequestOptions = {}): Promise<Machine[]> {
    this.requireSignedIn();
    return this.request({
      method: "GET",
      path: "api/machines",
      schema: array(Machine),
      options,
    });
  }

  async renameMachine(
    machineId: string,
    name: string,
    options: RequestOptions = {},
  ): Promise<Machine> {
    this.requireSignedIn();
    return this.request({
      method: "PATCH",
      path: machinePath(machineId),
      body: { name },
      schema: Machine,
      options,
    });
  }

  async removeMachine(machineId: string, options: RequestOptions = {}): Promise<void> {
    await this.delete(machinePath(machineId), options);
  }

  async endSessions(machineId: string, options: RequestOptions = {}): Promise<void> {
    await this.delete(`${machinePath(machineId)}/sessions`, options);
  }

  async previewComputer(fragment: string, options: RequestOptions = {}): Promise<PendingComputer> {
    this.requireSignedIn();
    const pending = await prepareHostSignIn({
      fragment,
      userId: this.user.id,
      serverUrl: this.api.serverUrl,
      fetch: this.api.fetch,
      signal: options.signal,
    });
    return {
      machine: pending.machine,
      approve: async () => {
        options.signal?.throwIfAborted();
        const device = await this.registerBrowser();
        this.requireSignedIn();
        return pending.approve(device.publicKey);
      },
    };
  }

  async registerBrowser(): Promise<Device> {
    this.requireSignedIn();
    this.registration ??= this.register().catch((error: unknown) => {
      this.registration = null;
      throw error;
    });
    return this.registration;
  }

  connect(
    { id: machineId, hostKey }: Pick<Machine, "id" | "hostKey">,
    options: AccountConnectOptions,
  ): Session {
    this.requireSignedIn();
    const permissions = options.viewOnly ? (["view"] as const) : (["view", "control"] as const);
    return connect({
      ...options,
      serverUrl: this.api.serverUrl,
      machineId,
      hostKey,
      getGrant: async ({ viewerKey }) => {
        const device = await this.registerBrowser();
        return device.signGrant({ machineId, viewerKey, permissions });
      },
    });
  }

  async signOut(options: RequestOptions = {}): Promise<void> {
    if (this.signedOut) return;
    await this.request({
      method: "POST",
      path: "api/auth/sign-out",
      body: {},
      schema: unknown(),
      options,
    });
    this.signedOut = true;
  }

  private request<const Schema extends GenericSchema>(
    call: Call<Schema>,
  ): Promise<InferOutput<Schema>> {
    return this.api.request({ ...call, expectedUserId: this.user.id });
  }

  private async delete(path: string, options: RequestOptions): Promise<void> {
    this.requireSignedIn();
    await this.request({ method: "DELETE", path, schema: NoContent, options });
  }

  private async register(): Promise<Device> {
    const device = await this.open(this.user.id);
    await this.request({
      method: "POST",
      path: "api/devices",
      body: {
        expectedUserId: this.user.id,
        device: { proof: await device.proveKey(this.api.serverUrl), label: this.label },
      },
      schema: RegisteredDevice,
      options: { signal: AbortSignal.timeout(REGISTRATION_TIMEOUT_MS) },
    });
    return device;
  }

  private requireSignedIn(): void {
    if (this.signedOut) throw new OpenDeskError("unauthorized", "This account has signed out");
  }
}
