// Include only the SVG paths referenced by the application. New literal icon
// names are discovered on build, and a misspelling fails the build.
import { globSync, readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
const mdi = createRequire(import.meta.url)('@mdi/js')
const root = fileURLToPath(new URL('../src/', import.meta.url))
const virtual = 'virtual:panel-icons'
export function panelIconPaths() {
  const paths = {}
  for (const file of globSync('**/*.{vue,ts}', { cwd: root })) {
    const text = readFileSync(join(root, file), 'utf8')
    for (const [name] of text.matchAll(/\bmdi-[a-z0-9]+(?:-[a-z0-9]+)*/g)) {
      const key = name.replace(/-([a-z0-9])/g, (_, c) => c.toUpperCase())
      if (!Object.hasOwn(mdi, key)) throw new Error(`Unknown SVG icon ${name} in ${file}`)
      paths[name] = mdi[key]
    }
  }
  return paths
}
export default function panelIcons() {
  return { name: 'panel-svg-icons',
    resolveId(id) { if (id === virtual) return '\0' + virtual },
    load(id) { if (id === '\0' + virtual) return 'export default ' + JSON.stringify(panelIconPaths()) },
    handleHotUpdate(ctx) {
      if (/\.(ts|vue)$/.test(ctx.file)) {
        const mod = ctx.server.moduleGraph.getModuleById('\0' + virtual)
        if (mod) return [...ctx.modules, mod]
      }
    },
  }
}
