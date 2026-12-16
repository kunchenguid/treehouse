import pathlib, re, subprocess, json
root=pathlib.Path.cwd()
ev=pathlib.Path('~/.no-mistakes/evidence/01MA02EKW5H34T8EHN5ZMEKY6P')
base=(root/'.validation/base-readme.md').read_text()
reference=(root/'docs/reference.md').read_text()
install=(root/'docs/install.md').read_text()
report=[]
# Owned public text contracts, not proxies for executable behavior.
for name,nextname in [('How It Works','CLI Reference'),('CLI Reference','Configuration'),('Configuration','Development')]:
    start=base.index('## '+name+'\n')
    end=base.index('## '+nextname+'\n',start)
    section=base[start:end].strip()
    assert section in reference, name
    report.append(f'{name}: complete original section and subsections preserved byte-for-byte.')
start=base.index('**Nix**')
end=base.index('\n## ',start)
assert base[start:end].strip() in install
report.append('Alternate Nix, Go, and source instructions: complete original text preserved byte-for-byte.')
start=base.index('## Development\n')
end=base.find('\n## ', start+1)
section=base[start:end if end!=-1 else None].strip()
assert section in reference
report.append('Development: complete original section preserved byte-for-byte.')
english=(root/'README.md').read_text()
fences=lambda text: re.findall(r'```[^\n]*\n(.*?)```',text,re.S)
commands=fences(english)
for p in sorted(root.glob('README*.md')):
    blocks=fences(p.read_text())
    assert len(blocks)==4
    assert blocks[0]==commands[0]
    # Localized comments/prose allowed; shell tokens, sample checkout paths and output are not.
    assert blocks[3]==commands[3]
    for line in commands[1].splitlines():
        if line.startswith('🌳'):
            assert line in blocks[1],(p,line)
    for token in ('$ cd myproject','$ treehouse','$ claude','$ exit','treehouse get --lease'):
        assert token in p.read_text(),(p,token)
    report.append(f'{p.name}: installation command, shell tokens, path-only lease example, checkout path, and sample CLI output preserved.')
(ev/'documentation-contracts.txt').write_text('\n'.join(report)+'\n')
# Preview actual GitHub API HTML, with local navigation and GitHub Markdown styling.
preview=ev/'preview'
preview.mkdir(exist_ok=True)
files=list(root.glob('README*.md'))+[root/'docs/reference.md',root/'docs/install.md']
for p in files:
    relative=p.relative_to(root)
    rendered=(ev/'github-render'/(p.name+'.html')).read_text()
    rendered=re.sub(r'href="([^"#:]+\.md)(#[^"]*)?"',lambda m: 'href="'+m[1]+'.html'+(m[2] or '')+'"',rendered)
    out=preview/(str(relative)+'.html')
    out.parent.mkdir(exist_ok=True)
    css=(ev/'github-render/markdown.css').as_uri()
    out.write_text('<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><link rel="stylesheet" href="'+css+'"><style>body{background:#fff}.markdown-body{box-sizing:border-box;min-width:200px;max-width:980px;margin:32px auto;padding:32px;border:1px solid #d1d9e0;border-radius:6px}</style><article class="markdown-body">'+rendered+'</article>')
print('\n'.join(report))
