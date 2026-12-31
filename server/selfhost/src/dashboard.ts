import { join, sep } from "node:path";
import { type Brand, brandPage } from "./branded-page.ts";

const INDEX = "/index.html";
const HASHED_ASSETS = "/assets/";

async function listFiles(folder: string): Promise<Map<string, string>> {
  const files = new Map<string, string>();
  for await (const name of new Bun.Glob("**/*").scan({ cwd: folder, onlyFiles: true })) {
    files.set(`/${name.replaceAll(sep, "/")}`, join(folder, name));
  }
  return files;
}

function decodePath(url: string): string {
  const { pathname } = new URL(url);
  try {
    return decodeURIComponent(pathname);
  } catch {
    return pathname;
  }
}

export async function loadDashboard(folder: string, brand: Brand) {
  const files = await listFiles(folder).catch((error: unknown) => {
    throw new Error(`cannot read the dashboard folder ${folder}`, { cause: error });
  });
  const index = files.get(INDEX);
  if (!index) {
    throw new Error(
      `no index.html in ${folder}: build the dashboard or set OPENDESK_DASHBOARD_DIR`,
    );
  }
  const page = brandPage(await Bun.file(index).text(), brand);
  return (request: Request): Promise<Response> => {
    const path = decodePath(request.url);
    const found = files.get(path);
    const immutable = found !== undefined && path.startsWith(HASHED_ASSETS);
    const cacheControl = immutable ? "public, max-age=31536000, immutable" : "no-cache";
    if (found === undefined || found === index) {
      const headers = { "cache-control": cacheControl, "content-type": "text/html;charset=utf-8" };
      return Promise.resolve(new Response(page, { headers }));
    }
    const headers = { "cache-control": cacheControl };
    return Promise.resolve(new Response(Bun.file(found), { headers }));
  };
}
