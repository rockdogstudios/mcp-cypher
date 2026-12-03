import { defineConfig, type Plugin } from 'vite';
import { ripple } from '@ripple-ts/vite-plugin';
import { resolve, dirname, join, basename } from 'node:path';
import { readFileSync, readdirSync, existsSync } from 'node:fs';

function bundleNotices():Plugin {
  return {name:'cypher-bundle-notices',generateBundle(_options,bundle) {
    const packages=new Map<string,string>();
    for(const chunk of Object.values(bundle)) {
      if(chunk.type!=='chunk')continue;
      for(const [id, rendered] of Object.entries(chunk.modules)) {
        if(!id.includes('/node_modules/')||!rendered.renderedLength||id.startsWith('\0'))continue;
        let folder=dirname(id);
        while(folder.includes('/node_modules/')&&!existsSync(join(folder,'package.json')))folder=dirname(folder);
        if(!folder.includes('/node_modules/'))continue;
        const pkg=JSON.parse(readFileSync(join(folder,'package.json'),'utf8'));
        if(!pkg.name||!pkg.version)throw Error('Unidentified bundled module: '+basename(folder));
        const licenses=readdirSync(folder).filter(n=>/^(license|notice|copying)(\.|$)/i.test(n)).sort();
        if(!licenses.length)throw Error('Missing third-party notice: '+pkg.name);
        packages.set(pkg.name+' '+pkg.version,licenses.map(f=>readFileSync(join(folder,f),'utf8')).join('\n'));
      }
    }
    this.emitFile({type:'asset',fileName:'notices.txt',source:[...packages.entries()].sort(([a],[b])=>a.localeCompare(b)).map(([name,license])=>name+'\n'+license).join('\n\n')+'\n'});
  }};
}
export default defineConfig({base:'/oauth/book/',plugins:[ripple(),bundleNotices()],build:{target:'es2024',outDir:resolve(import.meta.dirname,'../../transport/book/dist'),emptyOutDir:true,rollupOptions:{output:{entryFileNames:'app.js',assetFileNames:'[name][extname]'}}}});
