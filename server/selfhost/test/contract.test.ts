import { afterAll, beforeAll, describe, test } from "bun:test";
import { runServerContract } from "@dididesk/server/contract";
import { startSelfhostServer } from "./support/selfhost-server.ts";

runServerContract({ describe, test, beforeAll, afterAll }, startSelfhostServer);
