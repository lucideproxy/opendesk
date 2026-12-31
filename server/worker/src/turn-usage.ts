const API = "https://api.cloudflare.com/client/v4/graphql";
const REQUEST_TIMEOUT_MS = 2500;
const MINUTE_MS = 60_000;
const DAY_MS = 24 * 60 * MINUTE_MS;

const query = `
  query TurnUsage($accountId: string!, $keyId: string!, $userHash: string!, $from: Time!, $to: Time!) {
    viewer {
      accounts(filter: { accountTag: $accountId }) {
        callsTurnUsageAdaptiveGroups(
          filter: {
            keyId: $keyId
            customIdentifier: $userHash
            datetimeMinute_geq: $from
            datetimeMinute_lt: $to
          }
          limit: 1
        ) {
          dimensions { keyId customIdentifier }
          sum { ingressBytes egressBytes }
        }
      }
    }
  }
`;

type Settings = { accountId: string; keyId: string; token: string };
type Fetch = (url: string, init: RequestInit) => Promise<Response>;
type Usage = { ingressBytes: number; egressBytes: number; from: string; to: string };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isBytes(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

function readTotals(body: unknown, keyId: string, userHash: string) {
  if (!isRecord(body) || !isRecord(body.data) || !isRecord(body.data.viewer)) return null;
  const { errors } = body;
  if (errors !== null && errors !== undefined && (!Array.isArray(errors) || errors.length !== 0)) {
    return null;
  }
  const { accounts } = body.data.viewer;
  if (!Array.isArray(accounts) || accounts.length !== 1 || !isRecord(accounts[0])) return null;
  const groups = accounts[0].callsTurnUsageAdaptiveGroups;
  if (!Array.isArray(groups)) return null;
  if (groups.length === 0) return { ingressBytes: 0, egressBytes: 0 };
  if (groups.length !== 1 || !isRecord(groups[0])) return null;
  const { dimensions, sum } = groups[0];
  if (!isRecord(dimensions) || !isRecord(sum)) return null;
  if (dimensions.keyId !== keyId || dimensions.customIdentifier !== userHash) return null;
  const { ingressBytes, egressBytes } = sum;
  if (!isBytes(ingressBytes) || !isBytes(egressBytes)) return null;
  return { ingressBytes, egressBytes };
}

export async function readTurnUsage(
  { accountId, keyId, token }: Settings,
  userHash: string,
  now: Date,
  send: Fetch = (url, init) => fetch(url, init),
): Promise<Usage | null> {
  if (!accountId.trim() || !keyId.trim() || !token.trim() || !userHash.trim()) return null;
  try {
    const end = Math.floor(now.getTime() / MINUTE_MS) * MINUTE_MS;
    const from = new Date(end - DAY_MS).toISOString();
    const to = new Date(end).toISOString();
    const response = await send(API, {
      method: "POST",
      headers: { authorization: `Bearer ${token}`, "content-type": "application/json" },
      redirect: "manual",
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
      body: JSON.stringify({ query, variables: { accountId, keyId, userHash, from, to } }),
    });
    if (!response.ok) {
      await response.body?.cancel();
      return null;
    }
    const totals = readTotals(await response.json(), keyId, userHash);
    return totals && { ...totals, from, to };
  } catch {
    return null;
  }
}
