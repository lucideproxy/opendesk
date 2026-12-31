export function readServerOrigin(address: string | undefined): string {
  if (!address || !/^https?:\/\//.test(address) || !URL.canParse(address)) {
    throw new Error("set OPENDESK_URL to the address of your OpenDesk server");
  }
  return new URL(address).origin;
}
