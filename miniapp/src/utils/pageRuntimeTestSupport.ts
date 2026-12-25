import * as Vue from 'vue'
import { createRenderer, nextTick } from 'vue'
import { expect } from 'vitest'
import { readFileSync } from 'node:fs'
import { parse, compileScript, compileTemplate } from '@vue/compiler-sfc'
import ts from 'typescript'

export type Node = { type: string; children: Node[]; parent?: Node; props: Record<string, any>; text?: string; [key: string]: any }
export const renderer = createRenderer<Node, Node>({
  createElement: type => ({ type, children: [], props: {}, tagName: type.toUpperCase(), addEventListener() {}, removeEventListener() {}, getRootNode() { return { activeElement: null } } }),
  createText: text => ({ type: '#text', text, children: [], props: {} }),
  createComment: text => ({ type: '#comment', text, children: [], props: {} }),
  setText: (node, text) => { node.text = text }, setElementText: (node, text) => { node.text = text },
  patchProp: (node, key, _old, value) => { node.props[key] = value },
  insert: (node, parent, anchor) => {
    if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node)
    node.parent = parent
    const index = anchor ? parent.children.indexOf(anchor) : -1
    if (index < 0) parent.children.push(node)
    else parent.children.splice(index, 0, node)
  },
  remove: node => { if (node.parent) node.parent.children = node.parent.children.filter(child => child !== node) },
  parentNode: node => node.parent || null,
  nextSibling: node => node.parent?.children[node.parent.children.indexOf(node) + 1] || null,
})
export function clientRender(component: any, relative: string) {
  const filename = new URL(relative, import.meta.url)
  const { descriptor } = parse(readFileSync(filename, 'utf8'))
  const script = compileScript(descriptor, { id: relative })
  const template = compileTemplate({ id: relative, filename: filename.pathname, source: descriptor.template!.content, compilerOptions: {
    bindingMetadata: script.bindings,
    hoistStatic: false,
    isCustomElement: tag => ['view', 'text', 'image', 'picker', 'radio-group', 'radio', 'switch', 'scroll-view', 'page-container', 'page-meta', 'checkbox-group', 'checkbox'].includes(tag),
  } })
  expect(template.errors).toEqual([])
  const javascript = ts.transpileModule(template.code, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText
  const code = javascript.replace(/import \{([^}]+)\} from ["']vue["'];?/g, (_all, bindings: string) => `const {${bindings.replace(/ as /g, ':')}}=Vue`).replace('export function render', 'function render')
  component.render = new Function('Vue', code + ';return render')(Vue)
}
export function text(node: Node): string { return (node.type === '#comment' ? '' : node.text || '') + node.children.map(text).join('') }
export function find(node: Node, predicate: (node: Node) => boolean): Node[] { return [...(predicate(node) ? [node] : []), ...node.children.flatMap(child => find(child, predicate))] }
export function hasClass(node: Node, name: string) { return String(node.props.class || '').split(/\s+/).includes(name) }
export function labels(root: Node, name: string) { return find(root, node => hasClass(node, name)).map(text) }
export async function settle() { for (let index = 0; index < 30; index++) await Promise.resolve(); await nextTick() }
