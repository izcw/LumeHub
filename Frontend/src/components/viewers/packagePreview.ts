import { HttpRangeReader, ZipReader, TextWriter } from '@zip.js/zip.js'
import { formatFileSize } from '@/utils/formatFileSize'

function tags(parent: Document | Element, name: string) {
  return Array.from(parent.getElementsByTagNameNS('*', name))
}

function runs(node: Element) {
  return tags(node, 't')
    .map((t) => t.textContent)
    .join('')
}

export async function packagePreview(src: string, ext: string, signal: AbortSignal) {
  const source = new HttpRangeReader(src, {
    fetch: (input, init) => fetch(input, { ...init, signal }),
  })
  const archive = new ZipReader(source)
  try {
    const entries = await archive.getEntries({ signal })
    if (['zip', 'jar', 'epub'].includes(ext)) {
      return entries
        .map((e) =>
          e.directory ? e.filename : e.filename + '\t' + formatFileSize(e.uncompressedSize),
        )
        .join('\n')
    }
    // Read only the relevant XML parts. Never extract files, resolve external links or run macros.
    let budget = 32 * 1024 * 1024
    async function xml(path: string) {
      const entry = entries.find((e) => e.filename === path)
      if (!entry || entry.directory || entry.encrypted || entry.uncompressedSize > budget)
        throw Error()
      const source = await entry.getData(new TextWriter(), {
        signal,
        checkSignature: true,
        onprogress(bytes) {
          if (bytes > budget) throw Error()
        },
      })
      budget -= entry.uncompressedSize
      if (/<!DOCTYPE/i.test(source)) throw Error()
      const doc = new DOMParser().parseFromString(source, 'application/xml')
      if (tags(doc, 'parsererror').length) throw Error()
      return doc
    }
    if (ext.startsWith('od')) {
      return tags(await xml('content.xml'), 'p')
        .map((p) => p.textContent)
        .join('\n')
    }
    if (ext.startsWith('do')) {
      return tags(await xml('word/document.xml'), 'p')
        .map(runs)
        .join('\n')
    }
    const slides = ext.startsWith('pp')
    const pattern = slides ? /^ppt\/slides\/slide\d+\.xml$/ : /^xl\/worksheets\/sheet\d+\.xml$/
    const parts = entries
      .map((e) => e.filename)
      .filter((p) => pattern.test(p))
      .sort((a, b) => a.localeCompare(b, 'en', { numeric: true }))
    const shared =
      !slides && entries.some((e) => e.filename === 'xl/sharedStrings.xml')
        ? tags(await xml('xl/sharedStrings.xml'), 'si').map(runs)
        : []
    const sections: string[] = []
    for (const [i, path] of parts.entries()) {
      const doc = await xml(path)
      if (slides) {
        sections.push('第 ' + (i + 1) + ' 张\n\n' + tags(doc, 'p').map(runs).join('\n'))
      } else {
        const rows = tags(doc, 'row').map((row) =>
          tags(row, 'c')
            .map((c) => {
              const v = tags(c, 'v')[0]?.textContent ?? ''
              const t = c.getAttribute('t')
              const text = t === 's' ? shared[Number(v)] : t === 'inlineStr' ? runs(c) : v
              return (c.getAttribute('r') || '') + '  ' + (text ?? '')
            })
            .join('\t'),
        )
        sections.push('工作表 ' + (i + 1) + '\n\n' + rows.join('\n'))
      }
    }
    return sections.join('\n\n')
  } finally {
    await archive.close()
  }
}
