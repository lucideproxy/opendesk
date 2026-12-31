const SAFE_METHODS = ["GET", "HEAD"];

function viewerCookies(serverOrigin: string) {
  const secure = serverOrigin.startsWith("https:") ? "__Secure-" : "";
  const names = ["session_token", "dont_remember"].map((key) => `${secure}better-auth.${key}`);
  const server = new Bun.CryptoHasher("sha256").update(serverOrigin).digest("hex").slice(0, 24);
  const prefix = `opendesk-${server}-`;
  const allowed = (pair: string) => names.some((name) => pair.startsWith(`${name}=`));
  return {
    send(header: string) {
      return header
        .split(";")
        .map((part) => part.trim())
        .filter((part) => part.startsWith(prefix))
        .map((part) => part.slice(prefix.length))
        .filter(allowed)
        .join("; ");
    },
    receive(cookie: string) {
      if (!allowed(cookie) || /;\s*domain\s*=/i.test(cookie)) return null;
      return prefix + cookie;
    },
  };
}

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
  const headers = pick(request.headers, ["content-type", "x-opendesk-expected-user"]);
  const cookies = viewerCookies(serverOrigin);
  const session = cookies.send(request.headers.get("cookie") ?? "");
  if (session) headers.set("cookie", session);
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
  for (const cookie of answer.headers.getSetCookie()) {
    const local = cookies.receive(cookie);
    if (local) answered.append("set-cookie", local);
  }
  return new Response(answer.body, { status: answer.status, headers: answered });
}
