const HASHED_ASSETS = "/assets/";

export async function serveDashboard(assets: Fetcher, request: Request): Promise<Response> {
  const response = await assets.fetch(request);
  const isPage = response.headers.get("content-type")?.startsWith("text/html");
  if (!response.ok || isPage || !new URL(request.url).pathname.startsWith(HASHED_ASSETS)) {
    return response;
  }
  const cached = new Response(response.body, response);
  cached.headers.set("cache-control", "public, max-age=31536000, immutable");
  return cached;
}
