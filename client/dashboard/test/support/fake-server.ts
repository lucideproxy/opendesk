export type Call = { method: string; path: string; body: unknown; headers: Headers };
type Handler = (body: unknown) => Response | Promise<Response>;

const calls: Call[] = [];
let handlers = new Map<string, Handler>();

export function json(body: unknown, status = 200): Response {
  return Response.json(body, { status });
}

export function refusal(status: number, code: string, message = code): Response {
  return json({ error: { code, message } }, status);
}

globalThis.fetch = ((input: string | URL, init: RequestInit = {}) => {
  const path = new URL(input, "https://desk.example.com").pathname;
  const method = init.method ?? "GET";
  const body: unknown = typeof init.body === "string" ? JSON.parse(init.body) : undefined;
  calls.push({ method, path, body, headers: new Headers(init.headers) });
  const handler = handlers.get(`${method} ${path}`);
  return Promise.resolve(handler ? handler(body) : refusal(404, "not-found"));
}) as typeof fetch;

export function serve(routes: Record<string, Handler>): Call[] {
  calls.length = 0;
  handlers = new Map(Object.entries(routes));
  return calls;
}
