/**
 * Browser-side WebAuthn helpers. The go-webauthn server speaks base64url in
 * its JSON ceremony payloads; the browser credential API needs ArrayBuffers.
 */

function base64urlToBuffer(value: string): ArrayBuffer {
  const base64 = value.replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64 + "=".repeat((4 - (base64.length % 4)) % 4);
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes.buffer;
}

function bufferToBase64url(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let binary = "";
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

export function passkeysSupported(): boolean {
  return typeof window !== "undefined" && !!window.PublicKeyCredential && !!navigator.credentials;
}

/* eslint-disable @typescript-eslint/no-explicit-any */
function decodeCreationOptions(options: any): any {
  return {
    ...options,
    challenge: base64urlToBuffer(options.challenge),
    user: { ...options.user, id: base64urlToBuffer(options.user.id) },
    excludeCredentials: (options.excludeCredentials ?? []).map((cred: any) => ({
      ...cred,
      id: base64urlToBuffer(cred.id),
    })),
  };
}

function decodeRequestOptions(options: any): any {
  return {
    ...options,
    challenge: base64urlToBuffer(options.challenge),
    allowCredentials: (options.allowCredentials ?? []).map((cred: any) => ({
      ...cred,
      id: base64urlToBuffer(cred.id),
    })),
  };
}

function encodeCredential(credential: any): any {
  const response = credential.response;
  const encoded: any = {
    id: credential.id,
    type: credential.type,
    rawId: bufferToBase64url(credential.rawId),
    response: {
      clientDataJSON: bufferToBase64url(response.clientDataJSON),
    },
  };
  if (response.attestationObject) {
    encoded.response.attestationObject = bufferToBase64url(response.attestationObject);
  }
  if (response.authenticatorData) {
    encoded.response.authenticatorData = bufferToBase64url(response.authenticatorData);
  }
  if (response.signature) {
    encoded.response.signature = bufferToBase64url(response.signature);
  }
  if (response.userHandle) {
    encoded.response.userHandle = bufferToBase64url(response.userHandle);
  }
  return encoded;
}
/* eslint-enable @typescript-eslint/no-explicit-any */

function sessionHeaders(csrfToken: string): HeadersInit {
  return { "Content-Type": "application/json", "X-CSRF-Token": csrfToken };
}

/** Reads the server's plain-language error message when there is one. */
async function serverMessage(response: Response, fallback: string): Promise<string> {
  try {
    const body = (await response.json()) as { error?: { message?: string } };
    return body.error?.message ?? fallback;
  } catch {
    return fallback;
  }
}

/** Run the enrollment ceremony: begin on the server, create in the browser,
 * finish on the server. Requires the session CSRF token. */
export async function enrollPasskey(csrfToken: string, label: string): Promise<void> {
  const begin = await fetch("/api/v1/auth/passkeys/register/begin", {
    method: "POST",
    headers: sessionHeaders(csrfToken),
    body: "{}",
  });
  if (!begin.ok) {
    throw new Error(await serverMessage(begin, "could not start passkey setup"));
  }
  const options = (await begin.json()) as { publicKey: unknown };
  const credential = await navigator.credentials.create({
    publicKey: decodeCreationOptions(options.publicKey as never) as PublicKeyCredentialCreationOptions,
  });
  if (!credential) {
    throw new Error("the passkey ceremony was cancelled");
  }
  const finish = await fetch("/api/v1/auth/passkeys/register/finish", {
    method: "POST",
    headers: { ...sessionHeaders(csrfToken), "X-Passkey-Label": label },
    body: JSON.stringify(encodeCredential(credential)),
  });
  if (!finish.ok) {
    throw new Error(await serverMessage(finish, "the passkey could not be registered"));
  }
}

/** Run the second-factor assertion ceremony for the signed-in member. */
export async function verifyPasskey(csrfToken: string): Promise<void> {
  const begin = await fetch("/api/v1/auth/passkeys/assert/begin", {
    method: "POST",
    headers: sessionHeaders(csrfToken),
    body: "{}",
  });
  if (!begin.ok) {
    throw new Error(await serverMessage(begin, "no passkey is registered on this account"));
  }
  const options = (await begin.json()) as { publicKey: unknown };
  const credential = await navigator.credentials.get({
    publicKey: decodeRequestOptions(options.publicKey as never) as PublicKeyCredentialRequestOptions,
  });
  if (!credential) {
    throw new Error("the passkey ceremony was cancelled");
  }
  const finish = await fetch("/api/v1/auth/passkeys/assert/finish", {
    method: "POST",
    headers: sessionHeaders(csrfToken),
    body: JSON.stringify(encodeCredential(credential)),
  });
  if (!finish.ok) {
    throw new Error(await serverMessage(finish, "the passkey verification failed"));
  }
}

/** Removes one passkey the member owns. */
export async function removePasskey(csrfToken: string, id: number): Promise<void> {
  const response = await fetch(`/api/v1/auth/passkeys/${id}`, {
    method: "DELETE",
    headers: sessionHeaders(csrfToken),
  });
  if (!response.ok) {
    throw new Error(await serverMessage(response, "the passkey could not be removed"));
  }
}
