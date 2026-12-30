import { ask, api, Refusal } from "./api/client";

/** Browsers offer passkeys on trusted addresses only. */
export const passkeysHere = () => isSecureContext && "PublicKeyCredential" in window;

type Options = { publicKey: Record<string, unknown> };
type Descriptor = { id: string };

function bytes(text: string): ArrayBuffer {
  const raw = atob(text.replace(/-/g, "+").replace(/_/g, "/"));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0)).buffer;
}

function text(buffer: ArrayBuffer | null): string | undefined {
  if (!buffer) return undefined;
  return btoa(String.fromCharCode(...new Uint8Array(buffer)))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
}

const descriptors = (list: unknown) => ((list ?? []) as Descriptor[]).map((d) => ({ ...d, id: bytes(d.id) }));

async function touch(run: () => Promise<Credential | null>): Promise<PublicKeyCredential> {
  try {
    const credential = await run();
    if (credential) return credential as PublicKeyCredential;
  } catch {
    // The browser hides why: the person stopped, the time ran out, or the key is already here.
  }
  throw new Refusal("passkeyStopped", "the browser made no passkey");
}

export async function addPasskey(name: string) {
  const { ceremony, options } = await ask(api.POST("/security/passkeys"));
  const o = (options as Options).publicKey;
  const user = o.user as { id: string; name: string; displayName: string };
  const made = await touch(() =>
    navigator.credentials.create({
      publicKey: {
        ...o,
        challenge: bytes(o.challenge as string),
        user: { ...user, id: bytes(user.id) },
        excludeCredentials: descriptors(o.excludeCredentials),
      } as unknown as PublicKeyCredentialCreationOptions,
    }),
  );
  const answer = made.response as AuthenticatorAttestationResponse;
  const response = {
    id: made.id,
    rawId: text(made.rawId),
    type: made.type,
    response: { clientDataJSON: text(answer.clientDataJSON), attestationObject: text(answer.attestationObject), transports: answer.getTransports() },
  };
  await ask(api.POST("/security/passkeys/finish", { body: { ceremony, name, response } }));
}

export async function signInWithPasskey() {
  const { ceremony, options } = await ask(api.POST("/session/passkey"));
  const o = (options as Options).publicKey;
  const used = await touch(() =>
    navigator.credentials.get({
      publicKey: { ...o, challenge: bytes(o.challenge as string), allowCredentials: descriptors(o.allowCredentials) } as PublicKeyCredentialRequestOptions,
    }),
  );
  const answer = used.response as AuthenticatorAssertionResponse;
  const response = {
    id: used.id,
    rawId: text(used.rawId),
    type: used.type,
    response: {
      clientDataJSON: text(answer.clientDataJSON),
      authenticatorData: text(answer.authenticatorData),
      signature: text(answer.signature),
      userHandle: text(answer.userHandle),
    },
  };
  return ask(api.POST("/session/passkey/finish", { body: { ceremony, response } }));
}
