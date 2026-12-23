import type { ApiErrorCode } from "@dididesk/protocol";

const STATUS: Record<ApiErrorCode, number> = {
  "bad-request": 400,
  unauthorized: 401,
  forbidden: 403,
  "not-found": 404,
  conflict: 409,
  expired: 410,
  "rate-limited": 429,
  internal: 500,
};

export class ApiFailure extends Error {
  readonly code: ApiErrorCode;

  constructor(code: ApiErrorCode, message: string) {
    super(message);
    this.name = "ApiFailure";
    this.code = code;
  }

  toResponse(headers: HeadersInit = {}): Response {
    return Response.json(
      { error: { code: this.code, message: this.message } },
      { status: STATUS[this.code], headers },
    );
  }
}
