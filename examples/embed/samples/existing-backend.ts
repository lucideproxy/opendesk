import {
  fromBase64Url,
  type SigningKey,
  signingKeyFromSeed,
  signGrant,
} from "@dididesk/client/server";
import type { BunRequest } from "bun";
import * as v from "valibot";

export type YourBackend<Subscription> = {
  origin: string;
  projectKey: SigningKey;
  authenticate: (
    request: Request,
  ) => Promise<{ userId: string; subscription: Subscription } | null>;
  isSubscriptionActive: (subscription: Subscription) => boolean;
  ownsMachine: (userId: string, machineId: string) => Promise<boolean>;
};

const Body = v.object({ viewerKey: v.pipe(v.string(), v.regex(/^[A-Za-z0-9_-]{43}$/)) });

export function readProjectKey(secret: string): Promise<SigningKey> {
  return signingKeyFromSeed(fromBase64Url(secret));
}

export function desktopGrant<Subscription>(backend: YourBackend<Subscription>) {
  return async (request: BunRequest<"/api/desktop/:machineId/grant">): Promise<Response> => {
    if (request.headers.get("origin") !== backend.origin)
      return new Response(null, { status: 403 });
    const session = await backend.authenticate(request);
    if (!session) return new Response(null, { status: 401 });
    if (!backend.isSubscriptionActive(session.subscription)) {
      return new Response(null, { status: 403 });
    }
    const { machineId } = request.params;
    if (!(await backend.ownsMachine(session.userId, machineId))) {
      return new Response(null, { status: 404 });
    }
    const body = v.safeParse(Body, await request.json().catch(() => null));
    if (!body.success) return new Response(null, { status: 400 });
    const grant = await signGrant(backend.projectKey, {
      sub: session.userId,
      aud: machineId,
      vk: body.output.viewerKey,
      perm: ["view", "control"],
    });
    return Response.json({ grant });
  };
}

export function serve<Subscription>(backend: YourBackend<Subscription>, port: number) {
  return Bun.serve({
    port,
    routes: {
      "/api/desktop/:machineId/grant": { POST: desktopGrant(backend) },
    },
    fetch: () => new Response(null, { status: 404 }),
  });
}
