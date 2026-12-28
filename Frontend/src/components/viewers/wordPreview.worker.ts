import { find, read } from 'cfb'

// Word 97–2003 stores the main story in runs indexed by the CLX piece table.
function extract(buffer: ArrayBuffer) {
  const file = read(new Uint8Array(buffer), { type: 'array' })
  function stream(name: string) {
    const data = find(file, name)?.content
    if (!data) throw Error()
    return new DataView(Uint8Array.from(data).buffer)
  }
  const doc = stream('WordDocument')
  const flags = doc.getUint16(10, true)
  if (doc.getUint16(0, true) !== 0xa5ec || flags & 0x8100) throw Error()
  const table = stream(flags & 0x200 ? '1Table' : '0Table')
  const length = doc.getUint32(76, true)
  let pos = doc.getUint32(418, true)
  while (table.getUint8(pos) === 1) pos += 3 + table.getUint16(pos + 1, true)
  if (table.getUint8(pos) !== 2) throw Error()
  const count = (table.getUint32(pos + 1, true) - 4) / 12
  pos += 5
  if (!Number.isInteger(count) || count < 1 || pos + 12 * count + 4 > table.byteLength)
    throw Error()
  const text: string[] = []
  for (let i = 0; i < count; i++) {
    const start = table.getUint32(pos + i * 4, true)
    if (start >= length) break
    const end = Math.min(length, table.getUint32(pos + i * 4 + 4, true))
    const offset = table.getUint32(pos + (count + 1) * 4 + i * 8 + 2, true)
    const single = !!(offset & 0x40000000)
    const bytes = new Uint8Array(
      doc.buffer,
      (offset & 0x3fffffff) / (single ? 2 : 1),
      (end - start) * (single ? 1 : 2),
    )
    text.push(new TextDecoder(single ? 'windows-1252' : 'utf-16le').decode(bytes))
  }
  return text
    .join('')
    .replace(/[\r\v\f]/g, '\n')
    .replace(/\x07/g, '\t')
    .replace(/[\x00-\x08\x0e-\x1f]/g, '')
}

self.onmessage = ({ data }) => {
  try {
    self.postMessage(extract(data))
  } catch {
    self.postMessage(null)
  }
}
