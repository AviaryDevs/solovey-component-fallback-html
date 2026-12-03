import assert from 'node:assert/strict'
import {createHash} from 'node:crypto'
import {readFileSync,writeFileSync} from 'node:fs'
import {pathToFileURL} from 'node:url'

export function readProjection() {
 const {version,references,registryProjectionSHA256}=JSON.parse(readFileSync(new URL('../.github/solovey-sources.json',import.meta.url)))
 assert.equal(version,1)
 assert.equal(createHash('sha256').update(JSON.stringify({version,references})).digest('hex'),registryProjectionSHA256,'Source projection drift')
 return references
}

export function catalogURL(raw) {
 assert.match(raw,/^https:\/\/raw\.githubusercontent\.com\/[A-Za-z0-9-]+\/solovey-fallback-pages$/)
 return `${raw}/main/templates/catalog.json`
}

export function updateCatalogLiteral(text,url) {
 const literal=/^([ \t]*defaultRemoteTemplateCatalogURL[ \t]*=[ \t]*)"[^"\r\n]+"([ \t]*)(?=\r?$)/gm
 assert.equal([...text.matchAll(literal)].length,1,'Expected one Go catalog default literal')
 return text.replace(literal,(_match,left,right)=>left+JSON.stringify(url)+right)
}

if(process.argv[1]&&import.meta.url===pathToFileURL(process.argv[1]).href) {
 const mode=process.argv[2]
 assert.ok(mode==='--check'||mode==='--write','Use --check or --write')
 const file=new URL('../service/remote_templates.go',import.meta.url)
 const actual=readFileSync(file,'utf8')
 const expected=updateCatalogLiteral(actual,catalogURL(readProjection()['fallback-pages.raw']))
 if(mode==='--write'&&expected!==actual)writeFileSync(file,expected)
 if(mode==='--check')assert.equal(actual,expected,'Stale compiled catalog default')
 console.log(expected===actual?'Catalog default is current':'Updated catalog default')
}
