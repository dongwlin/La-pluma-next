import { readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import openapiTS, { astToString } from 'openapi-typescript'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const input = process.argv[2] ?? process.env.LA_PLUMA_OPENAPI_URL ?? 'http://127.0.0.1:3000/api/openapi.json'
const output = process.argv[3]
  ? path.resolve(process.argv[3])
  : path.join(root, 'apps/web/src/shared/api/openapi.d.ts')

const documentText = input.startsWith('http://') || input.startsWith('https://')
  ? await fetch(input).then(async response => {
      if (!response.ok) throw new Error(`OpenAPI request failed: ${response.status}`)
      return response.text()
    })
  : await readFile(path.resolve(input), 'utf8')

const document: unknown = JSON.parse(documentText)
const ast = await openapiTS(document as Parameters<typeof openapiTS>[0], { alphabetize: true })
const contents = astToString(ast)
await writeFile(output, contents)
console.log(`Generated ${path.relative(root, output)}`)
