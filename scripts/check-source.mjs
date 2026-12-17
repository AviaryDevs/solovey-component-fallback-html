import fs from 'node:fs'
import path from 'node:path'
import assert from 'node:assert/strict'
import {createHash} from 'node:crypto'
import {execFileSync} from 'node:child_process'
import {fileURLToPath} from 'node:url'
import {catalogURL, readProjection, updateCatalogLiteral} from './catalog-source.mjs'

const root=fileURLToPath(new URL('../',import.meta.url))
assert.equal(process.env.GOWORK,'off','qualification requires GOWORK=off')
assert.ok((process.env.GOFLAGS??'').split(/\s+/).every(flag=>!flag||flag==='-mod=readonly'),'source qualification rejects Go flag substitution')
const references=readProjection()
const own=references['component-fallback-html.module'],host=references['host.module']
assert.match(own,/^github\.com\/[A-Za-z0-9-]+\/solovey-component-fallback-html$/)
assert.match(host,/^github\.com\/[A-Za-z0-9-]+\/solovey-host$/)
const mod=JSON.parse(execFileSync('go',['mod','edit','-json'],{cwd:root,encoding:'utf8'}))
assert.equal(mod.Module.Path,own)
assert.ok(!(mod.Replace??[]).length,'source module replacements are forbidden')
assert.deepEqual(Object.fromEntries((mod.Require??[]).filter(item=>!item.Indirect).map(item=>[item.Path,item.Version])),{[host]:'v0.12.17','golang.org/x/net':'v0.62.0','gorm.io/driver/sqlite':'v1.6.0','gorm.io/gorm':'v1.31.1'},'unreviewed source module requirements')
const source=JSON.parse(fs.readFileSync(path.join(root,'SOURCE_PROVENANCE.json')))
assert.equal(source.component,'fallback-html')
assert.equal(source.originalCommit,'04bb0c72a779d89b1763885743ac048db8dd1241')
assert.equal(createHash('sha256').update(fs.readFileSync(path.join(root,'LICENSE'))).digest('hex'),source.licenseSHA256,'original license changed')
execFileSync('git',['merge-base','--is-ancestor',source.filteredHistoryCommit,'HEAD'],{cwd:root,stdio:'pipe'})
const originalRepo=new URL(source.originalRepository)
assert.equal(originalRepo.origin,'https://github.com')
const originalOwner=/^\/([A-Za-z0-9-]+)\/solovey-ui$/.exec(originalRepo.pathname)?.[1]
assert.ok(originalOwner,'Invalid original source attribution')
const projectedModules=new Set([own,host])
const catalogSource='service/remote_templates.go'
const activeCatalog=catalogURL(references['fallback-pages.raw'])
const originalCatalog=catalogURL(`https://raw.githubusercontent.com/${originalOwner}/solovey-fallback-pages`)
function originalBytes(name) {
 const bytes=fs.readFileSync(path.join(root,name))
 if(!name.endsWith('.go'))return bytes
 let text=bytes.toString('utf8').replace(/(^[ \t]*(?:import[ \t]+)?(?:[.\w]+[ \t]+)?")(github\.com\/[A-Za-z0-9-]+\/solovey-[a-z0-9-]+)(?=\/|")/gm,
  (match,leading,module)=>projectedModules.has(module)?leading+`github.com/${originalOwner}/${module.split('/')[2]}`:match)
 if(name===catalogSource) {
  assert.equal(updateCatalogLiteral(text,activeCatalog),text,'Stale catalog default; run node scripts/catalog-source.mjs --write')
  text=updateCatalogLiteral(text,originalCatalog)
 }
 if(name==='service/source_algorithms_test.go') {
  const testInput='resolveRemoteTemplateURL(defaultRemoteTemplateCatalogURL,'
  assert.equal(text.split(testInput).length-1,2,'Expected two scoped catalog test inputs')
  text=text.replaceAll(testInput,`resolveRemoteTemplateURL(${JSON.stringify(originalCatalog)},`)
 }
 return Buffer.from(text)
}
for(const record of source.files) {
 assert.ok(record.destination&&!record.destination.includes('..')&&!path.isAbsolute(record.destination))
 assert.equal(createHash('sha256').update(originalBytes(record.destination)).digest('hex'),record.destinationSHA256,`mapped source drift: ${record.destination}`)
}
for(const [name,expected] of Object.entries(source.authoredFiles??{}))assert.equal(createHash('sha256').update(originalBytes(name)).digest('hex'),expected,`authored source drift: ${name}`)
const output=execFileSync('go',['list','-deps','-test','-json','./...'],{cwd:root,encoding:'utf8',maxBuffer:16*1024*1024})
const packages=(output.match(/^{[\s\S]*?^}/gm)??[]).map(JSON.parse)
assert.ok(packages.length>0)
const allowed=new Set([own,host,'golang.org/x/net','golang.org/x/text','gorm.io/gorm','gorm.io/driver/sqlite','github.com/jinzhu/inflection','github.com/jinzhu/now','github.com/mattn/go-sqlite3'])
for(const pkg of packages)if(pkg.Module){assert.ok(allowed.has(pkg.Module.Path),`unapproved source dependency ${pkg.ImportPath}`);assert.ok(!pkg.Module.Replace,'source module substitution')}
const transfer=JSON.parse(fs.readFileSync(path.join(root,'owner-transfer.json')))
const git=(...args)=>execFileSync('git',args,{cwd:root,encoding:'utf8'}).trim()
assert.equal(transfer.version,1)
assert.equal(transfer.additionalTransfers.length,4,'expected content, target projection, readiness and status transfers')
for(const record of [transfer,...transfer.additionalTransfers]) {
 for(const sha of [record.sourceCommit,record.filteredHistory,record.relocation])assert.match(sha,/^[a-f0-9]{40}$/)
 git('merge-base','--is-ancestor',record.filteredHistory,record.relocation)
 git('merge-base','--is-ancestor',record.relocation,'HEAD')
 if(record.historyCommits!==undefined) {
  assert.equal(record.sourceRepository,'AviaryDevs/solovey-ui')
  assert.equal(Number(git('rev-list','--count',record.filteredHistory)),record.historyCommits)
  const originalCommits=git('log','--format=%(trailers:key=Original-Commit,valueonly)',record.filteredHistory).split(/\r?\n/).filter(Boolean)
  assert.equal(new Set(originalCommits).size,record.historyCommits)
  for(const commit of originalCommits)assert.match(commit,/^AviaryDevs\/solovey-ui@[a-f0-9]{40}$/)
 }
 for(const [original,relocated] of Object.entries(record.files)){
  const blob=git('rev-parse',record.filteredHistory+':'+original)
  assert.equal(blob,git('rev-parse',record.relocation+':'+relocated),relocated)
  if(record.historyCommits!==undefined) {
   const adapted=record.adaptedPaths?.[relocated]??relocated
   const mapped=source.files.find(item=>item.destination===adapted)
   assert.equal(mapped?.source,original,relocated)
   assert.equal(mapped?.originalBlob,blob,relocated)
   assert.equal(mapped?.originalCommit,record.sourceCommit,relocated)
  }
 }
}
const concreteStoreFiles=new Set(['authority/store.go','repository/schema.go','repository/store.go','repository/template.go','repository/targets.go'])
const concreteContentFiles=new Set(['service/file_content.go','service/file_storage.go'])
const walk=directory=>fs.readdirSync(directory,{withFileTypes:true}).flatMap(entry=>entry.name==='node_modules'||entry.name.startsWith('.')?[]:entry.isDirectory()?walk(path.join(directory,entry.name)):[path.join(directory,entry.name)])
for(const filename of walk(root).filter(name=>/\.(go|ts|vue)$/.test(name))) {
 const text=fs.readFileSync(filename,'utf8')
 if(filename.endsWith('.go')&&!filename.endsWith('_test.go')) {
  const relative=path.relative(root,filename).split(path.sep).join('/')
  assert.doesNotMatch(text,/"(?:syscall|unsafe|database\/[^"]*)"/,`Backend authority import in ${relative}`)
  if(!concreteContentFiles.has(relative))assert.doesNotMatch(text,/"(?:os(?:\/[^"]*)?|io\/fs)"/,`filesystem access outside the Fallback content owner: ${relative}`)
  if(!concreteStoreFiles.has(relative))assert.ok(!/"gorm[.]io\/[^"]*"/.test(text),'SQL outside the component repository: '+relative)
  assert.ok(!/\bgorm[.]Open\s*\(/.test(text),'Go source must accept the admitted connection: '+relative)
  assert.doesNotMatch(text,/\b(?:net\.(?:Dial|DialTimeout)|http\.(?:DefaultClient|DefaultTransport|Get|Post))\b/,`unowned outbound client in ${relative}`)
  if(relative!=='service/standalone_http.go')assert.doesNotMatch(text,/\b(?:net\.(?:Listen|ListenConfig|ListenPacket)|http\.(?:ListenAndServe|Serve)|tls\.LoadX509KeyPair)\b/,`listener or certificate access outside the standalone owner: ${relative}`)
 }
 assert.ok(!/github\.com\/[^/]+\/solovey-ui\//i.test(text),`Panel dependency ${filename}`)
 assert.ok(!/from\s+['"]@\//.test(text),`private UI import ${filename}`)
 assert.ok(!/\b(?:M[026][A-C]?|R7|Wave|Phase|Goal)[-_]\w+/.test(text),`development-stage identifier ${filename}`)
}
const tracked=execFileSync('git',['ls-files','-z'],{cwd:root,encoding:'utf8'}).split('\0').filter(Boolean)
assert.ok(!tracked.some(name=>name.includes('node_modules/')||name.startsWith('.frontend-check/')),'generated frontend output included')
const descriptors=JSON.parse(fs.readFileSync(path.join(root,'component.json')))
assert.equal(descriptors.id,'fallback-html')
assert.equal(descriptors.delivery,'in-process')
assert.equal(descriptors.defaultEnabled,false)
assert.equal(descriptors.database.tables.length,15)
console.log(JSON.stringify({status:'PASS',packages:packages.length,allowedModules:[...allowed],mappedSources:source.files.length,privatePanelImports:0,filteredHistoryPreserved:true}))
