import { h, type VNode, type FunctionalComponent } from 'vue'
import type { JSONContent } from '@tiptap/core'
const blocks: Record<string, string> = {
  doc: 'div',
  paragraph: 'p',
  bulletList: 'ul',
  orderedList: 'ol',
  listItem: 'li',
  blockquote: 'blockquote',
  codeBlock: 'pre',
}
const marks: Record<string, string> = {
  bold: 'strong',
  italic: 'i',
  underline: 'u',
  strike: 's',
  code: 'code',
}
export function validLink(s: string) {
  try {
    const url = new URL(s)
    return (
      /^https?:\/\//i.test(s) &&
      !url.username &&
      !url.password &&
      s.length <= 2048 &&
      !/[\\\n\r\t]/.test(s)
    )
  } catch {
    return false
  }
}
function node(n: JSONContent): VNode | string {
  if (n.type === 'text') {
    let value: string | VNode = n.text || ''
    for (const m of n.marks || []) {
      if (m.type === 'link' && validLink(m.attrs?.href))
        value = h(
          'a',
          { href: m.attrs!.href, target: '_blank', rel: 'noopener noreferrer', title: m.attrs!.href },
          [value],
        )
      else if (Object.hasOwn(marks, m.type)) value = h(marks[m.type], [value])
    }
    return value
  }
  if (n.type === 'hardBreak') return h('br')
  if (!n.type || !Object.hasOwn(blocks, n.type)) return ''
  const content = n.content?.map(node) || []
  if (!content.length && n.type === 'paragraph') content.push(h('br'))
  return h(
    blocks[n.type],
    n.type === 'orderedList' ? { start: n.attrs?.start } : n.type === 'doc' ? { class: 'rich' } : {},
    content,
  )
}
const RichText: FunctionalComponent<{ doc: JSONContent }> = ({ doc }) => node(doc)
export default RichText
