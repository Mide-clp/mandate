/** An API refusal: the HTTP status and the core's sentence. `cancelled` marks a write the operator chose not to sign
 * in for, so nothing was sent (callers need not show a second error; the toast already said so). */
export class ApiError extends Error {
  constructor(public status: number, message: string, public cancelled = false) { super(message); }
}
