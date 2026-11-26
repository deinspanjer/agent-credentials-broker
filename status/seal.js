export const inputTooLong = 'This input is too long.';

// Load the public key only after checking the byte length. Only ciphertext
// enters the host bridge, and a daemon restart invalidates its old RSA key.
export async function sealInput(publicKey, input) {
  const bytes = new TextEncoder().encode(input);
  let rawKey;
  try {
    if (!bytes.length) throw Error('Expected a non-empty input.');
    if (bytes.length > 4096) throw Error(inputTooLong);
    const publicKeyText = typeof publicKey === 'function' ? await publicKey() : publicKey;
    const rsa = await crypto.subtle.importKey('spki', Uint8Array.from(atob(publicKeyText), c => c.charCodeAt(0)),
      { name: 'RSA-OAEP', hash: 'SHA-256' }, false, ['encrypt']);
    rawKey = crypto.getRandomValues(new Uint8Array(32));
    const nonce = crypto.getRandomValues(new Uint8Array(12));
    const aes = await crypto.subtle.importKey('raw', rawKey, 'AES-GCM', false, ['encrypt']);
    const wrapped = new Uint8Array(await crypto.subtle.encrypt({ name: 'RSA-OAEP' }, rsa, rawKey));
    const encrypted = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce }, aes, bytes));
    const sealed = new Uint8Array(wrapped.length + nonce.length + encrypted.length);
    sealed.set(wrapped);
    sealed.set(nonce, wrapped.length);
    sealed.set(encrypted, wrapped.length + nonce.length);
    return btoa(String.fromCharCode(...sealed));
  } finally {
    rawKey?.fill(0);
    bytes.fill(0);
  }
}
