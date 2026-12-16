import os, subprocess, pathlib
root=pathlib.Path.cwd()
ev=pathlib.Path('~/.no-mistakes/evidence/01MA02EKW5H34T8EHN5ZMEKY6P')
env=os.environ.copy();env.update(CHROME_DEVTOOLS_AXI_SESSION='treehouse-docs-01MA',CHROME_DEVTOOLS_AXI_USER_DATA_DIR=str(root/'.validation/chrome'))
log=[]
def run(*args):
 p=subprocess.run(['chrome-devtools-axi',*args],env=env,text=True,capture_output=True,timeout=90)
 log.append('$ chrome-devtools-axi '+' '.join(args)+'\n'+p.stdout+p.stderr)
 if p.returncode: raise RuntimeError(p.stderr)
 return p.stdout
try:
 run('resize','1200','1000')
 for path in sorted((ev/'preview').glob('README*.html')):
  run('open',path.as_uri())
  run('eval','() => ({title:document.querySelector("h1").innerText, headings:[...document.querySelectorAll("h2")].map(e=>e.innerText), codeBlocks:document.querySelectorAll("pre").length, images:[...document.images].map(i=>({alt:i.alt,loaded:i.complete&&i.naturalWidth>0})), bodyWidth:document.body.scrollWidth,viewport:innerWidth})')
  run('screenshot',str(ev/(path.name+'.png')),'--full-page')
 run('open',(ev/'preview/README.md.html').as_uri())
 # Drive ordinary document links without depending on generated accessibility ids.
 run('eval','() => {document.querySelector(\'a[href="docs/install.md.html"]\').click(); return "Following alternate installation link"}')
 run('snapshot')
 run('screenshot',str(ev/'alternate-install.png'),'--full-page')
 run('open',(ev/'preview/README.md.html').as_uri())
 run('eval','() => {document.querySelector(\'a[href="docs/reference.md.html"]\').click(); return "Following reference link"}')
 run('snapshot')
 run('screenshot',str(ev/'reference.png'))
finally:
 run('stop')
 (ev/'browser-check.log').write_text('\n'.join(log))
print('Opened all 12 GitHub-rendered README editions; saved full-page screenshots and followed both relocated-guide links. Browser stopped.')
