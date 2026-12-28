import { $ } from "bun";
import { dirname } from "node:path";

function goTool(module: string, ...flags: string[]): string[] {
  return ["go", "run", ...flags, module];
}

const GOLANGCI_LINT = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0";

export const golangciLint = goTool(GOLANGCI_LINT);
export const golangciLintForWindows = goTool(
  GOLANGCI_LINT,
  "-exec",
  "env GOOS=windows CGO_ENABLED=0",
);
export const shellcheck = goTool("github.com/wasilibs/go-shellcheck/cmd/shellcheck@v0.12.0");
export const actionlint = goTool("github.com/rhysd/actionlint/cmd/actionlint@v1.7.12");

export async function projectFiles(...patterns: string[]): Promise<string[]> {
  const listed = await $`git ls-files --cached --others --exclude-standard -- ${patterns}`.text();
  const files = listed.split("\n").filter(Boolean);
  const present = await Promise.all(files.map((file) => Bun.file(file).exists()));
  return files.filter((_, index) => present[index]);
}

export async function goModules(): Promise<string[]> {
  return (await projectFiles("*go.mod")).map((file) => dirname(file));
}

export function nativeSources(): Promise<string[]> {
  return projectFiles("*.c", "*.h", "*.m");
}

async function findClangFormat(): Promise<string[] | null> {
  if (process.platform !== "darwin") return null;
  const found = await $`xcrun --find clang-format`.nothrow().quiet();
  return found.exitCode === 0 ? ["xcrun", "clang-format"] : null;
}

export const clangFormat = await findClangFormat();

const FIRST_SDK_WITH_LIQUID_GLASS = 26;

async function findIosSdk(): Promise<boolean> {
  if (process.platform !== "darwin") return false;
  const sdk = await $`xcrun --sdk iphonesimulator --show-sdk-version`.nothrow().quiet();
  return sdk.exitCode === 0 && Number.parseInt(sdk.text(), 10) >= FIRST_SDK_WITH_LIQUID_GLASS;
}

export const canBuildIos = await findIosSdk();
