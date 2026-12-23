import { runServerContract } from "@dididesk/server/contract";
import { afterAll, beforeAll, describe, test } from "vitest";
import { startWorkerServer } from "./worker-server.ts";

runServerContract({ describe, test, beforeAll, afterAll }, startWorkerServer);
