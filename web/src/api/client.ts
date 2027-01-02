import createClient from "openapi-fetch";

import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
type Schema<K extends keyof Schemas> = Omit<Schemas[K], "$schema">;

export type App = Schema<"App">;
export type Backups = Schema<"Backups">;
export type Bot = Schema<"Bot">;
export type BotInvitation = Schema<"BotInvitation">;
export type Bundle = Schema<"Bundle">;
export type Edge = Schema<"Edge">;
export type Hiding = Schema<"Hiding">;
export type OwnConfig = Schema<"OwnConfig">;
export type Online = Schema<"Online">;
export type Overview = Schema<"Overview">;
export type Path = Schema<"Path">;
export type PathHistory = Schema<"PathHistory">;
export type NewUser = Schema<"NewUser">;
export type Plan = Schema<"Plan">;
export type Profile = Schema<"Profile">;
export type Security = Schema<"Security">;
export type ServerSettings = Schema<"ServerSettings">;
export type ServiceStatus = Schema<"ServiceStatus">;
export type Session = Schema<"Session">;
export type Settings = Schema<"Settings">;
export type TunnelChoice = Schema<"TunnelChoice">;
export type User = Schema<"User">;
export type UserInput = Schema<"UserInput">;

/** What the server refuses, with a code that every language has a text for. */
export class Refusal extends Error {
  constructor(
    readonly code: string,
    detail: string,
  ) {
    super(detail);
  }
}

const headers = { "X-Requested-With": "panel" };

export const api = createClient<paths>({ baseUrl: "api", headers });

let signedOut = () => {};

/** Calls back when the server no longer knows this browser. */
export function onSignedOut(callback: () => void) {
  signedOut = callback;
}

function refuse(status: number, problem: unknown): never {
  const { code, detail } = (problem ?? {}) as { code?: string; detail?: string };
  if (code === "signedOut") signedOut();
  throw new Refusal(code ?? (status === 422 || status === 400 ? "input" : "internal"), detail ?? String(status));
}

async function reach<T>(request: Promise<T>): Promise<T> {
  try {
    return await request;
  } catch (error) {
    throw new Refusal("offline", String(error));
  }
}

/** Returns the body of an answer, or throws a Refusal. */
export async function ask<T>(request: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const { data, error, response } = await reach(request);
  if (!response.ok) refuse(response.status, error);
  return data as T;
}

/** Sends or fetches a file, for which the API has no JSON form. */
export async function askFile(path: string, init: RequestInit = {}): Promise<Response> {
  const response = await reach(fetch(`api${path}`, { ...init, headers: { ...headers, ...init.headers } }));
  if (!response.ok) refuse(response.status, await response.json().catch(() => null));
  return response;
}

/** Go writes an empty list as null. */
export function list<T>(items: T[] | null | undefined): T[] {
  return items ?? [];
}
