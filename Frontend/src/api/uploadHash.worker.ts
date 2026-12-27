// A local HTTP origin may not expose SubtleCrypto. Keep hashing off the UI
// thread and load this bundle only for browsers that need the fallback.
import { sha256 } from '@noble/hashes/sha2.js'
import { bytesToHex } from '@noble/hashes/utils.js'

self.onmessage = async (event: MessageEvent<Blob>) => {
  try {
    const bytes = await event.data.arrayBuffer()
    const hash = bytesToHex(sha256(new Uint8Array(bytes)))
    self.postMessage({ bytes, hash }, { transfer: [bytes] })
  } catch {
    self.postMessage(null)
  }
}
