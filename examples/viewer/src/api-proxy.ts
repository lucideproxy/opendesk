const SAFE_METHODS = ["GET", "HEAD"];

function pick(source: Headers, names: readonly string[]): Headers {
  const picked = new Headers();
  for (const name of names) {
    const value = source.get(name);
    if (value !== null) picked.set(name, value);
  }
  return picked;
}

export async function forwardToOpenDesk(request: Request, serverOrigin: string): Promise<Response> {
  const { origin, pathname, search } = new URL(request.url);
  if (!SAFE_METHODS.includes(request.method) && request.headers.get("origin") !== origin) {
    return new Response(null, { status: 403 });
  }
  const headers = pick(request.headers, ["content-type", "cookie"]);
  headers.set("origin", serverOrigin);
  const answer = await fetch(new URL(`${pathname}${search}`, serverOrigin), {
    method: request.method,
    headers,
    body: SAFE_METHODS.includes(request.method) ? null : await request.arrayBuffer(),
    redirect: "manual",
    signal: request.signal,
  });
  const answered = pick(answer.headers, ["content-type", "retry-after"]);
  answered.set("cache-control", "no-store");
  for (const cookie of answer.headers.getSetCookie()) answered.append("set-cookie", cookie);
  return new Response(answer.body, { status: answer.status, headers: answered });
}
