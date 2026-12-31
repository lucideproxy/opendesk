export async function signupCheck(): Promise<Record<string, string>> {
  let timer: number | undefined;
  try {
    const result = await Promise.race([
      readBrowser(),
      new Promise<null>((resolve) => {
        timer = window.setTimeout(() => resolve(null), 1500);
      }),
    ]);
    return result ? { "x-opendesk-signup-check": result } : {};
  } catch {
    return {};
  } finally {
    window.clearTimeout(timer);
  }
}

async function readBrowser() {
  const { load } = await import("@fingerprintjs/fingerprintjs");
  const agent = await load({ monitoring: false });
  const { visitorId } = await agent.get();
  const day = new Date().toISOString().slice(0, 10);
  const data = new TextEncoder().encode(`${window.location.origin}\n${day}\n${visitorId}`);
  const digest = await crypto.subtle.digest("SHA-256", data);
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}
