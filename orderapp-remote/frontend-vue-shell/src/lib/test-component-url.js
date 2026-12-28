import { readFileSync } from 'node:fs'
import { parse, compileScript } from '@vue/compiler-sfc'

// Compile the view under test with real JS dependencies and stub unrelated child views.
export function componentURL(path, imports = {}) {
  const file = new URL(path, import.meta.url)
  const { descriptor } = parse(readFileSync(file, 'utf8'), { filename: file.pathname })
  const code = compileScript(descriptor, { id: path, inlineTemplate: true }).content
    .replace(/from (['"])([^'"]+)\1/g, (_, quote, source) => {
      const url = imports[source] || (source.endsWith('.vue') ? 'data:text/javascript,export default {render(){return null}}'
        : source.startsWith('.') ? new URL(source.endsWith('.js') ? source : source + '.js', file).href : import.meta.resolve(source))
      return 'from ' + JSON.stringify(url)
    })
  return 'data:text/javascript;base64,' + Buffer.from(code).toString('base64')
}
