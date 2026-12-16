import os, pathlib, subprocess, json, pty, fcntl, termios, struct, select, time
root=pathlib.Path.cwd(); work=root/'.validation'; ev=pathlib.Path('~/.no-mistakes/evidence/01MA02EKW5H34T8EHN5ZMEKY6P')
env=os.environ.copy();env.update(HOME=str(work/'home'),XDG_CONFIG_HOME=str(work/'home/.config'),GIT_CONFIG_GLOBAL='/dev/null',GIT_CONFIG_NOSYSTEM='1',TREEHOUSE_NO_UPDATE_CHECK='1',SHELL='/bin/sh',PATH=str(work/'bin')+os.pathsep+os.environ['PATH'])
for k in list(env):
 if k.startswith('TREEHOUSE_') and k!='TREEHOUSE_NO_UPDATE_CHECK': del env[k]
log=[]
def run(args,cwd=None,ok=(0,)):
 p=subprocess.run(args,cwd=cwd or work,env=env,text=True,capture_output=True,timeout=60)
 log.append('$ '+' '.join(args)+'\n'+p.stdout+p.stderr+f'[exit {p.returncode}]\n')
 assert p.returncode in ok,(args,p.stdout,p.stderr)
 return p.stdout
try:
 seed=work/'seed';seed.mkdir()
 run(['git','init','-b','main',str(seed)])
 (seed/'README').write_text('Disposable quick-start repository.\n')
 run(['git','add','README'],seed)
 run(['git','-c','user.name=Test','-c','user.email=test@example.invalid','commit','-m','Seed disposable repo'],seed)
 remote=work/'origin.git';run(['git','clone','--bare',str(seed),str(remote)])
 repo=work/'myproject';run(['git','clone',str(remote),str(repo)])
 master,slave=pty.openpty();fcntl.ioctl(slave,termios.TIOCSWINSZ,struct.pack('HHHH',32,120,0,0))
 p=subprocess.Popen(['treehouse'],cwd=repo,env=env,stdin=slave,stdout=slave,stderr=slave,start_new_session=True)
 os.close(slave); output=b''; sent=False; deadline=time.time()+60
 try:
  while time.time()<deadline:
   if select.select([master],[],[],0.2)[0]:
    try: chunk=os.read(master,65536)
    except OSError: break
    if not chunk: break
    output+=chunk
    if b'Entered worktree' in output and not sent:
     os.write(master,b'pwd\nexit\n');sent=True
   if p.poll() is not None: break
  if p.poll() is None: p.kill()
  code=p.wait(timeout=10)
 finally: os.close(master)
 text=output.decode(errors='replace');log.append('$ treehouse [PTY 120x32; pwd; exit]\n'+text+f'\n[exit {code}]\n')
 assert code==0 and sent and 'Worktree returned to pool.' in text,text
 first=run(['treehouse','get','--lease'],repo).strip();assert pathlib.Path(first).is_absolute() and pathlib.Path(first).is_dir()
 data=json.loads(run(['treehouse','status','--json'],repo));assert any(x.get('leased') or x.get('status')=='leased' for x in data),data
 second=run(['treehouse','get','--lease'],repo).strip();assert second!=first
 run(['treehouse','return',second],repo)
 run(['treehouse','return',first],repo)
 data=json.loads(run(['treehouse','status','--json'],repo));assert all(x['status']=='available' for x in data),data
 before={p for p in (first,second) if pathlib.Path(p).exists()}
 run(['treehouse','prune'],repo,ok=(0,1))
 assert all(pathlib.Path(p).exists() for p in before)
 log.append('Observed: interactive entry/exit returned the slot; path-only lease output was usable; concurrent leases received distinct paths; return restored availability; prune without --yes kept both slots.\n')
finally:
 (ev/'quickstart.txt').write_text('\n'.join(log))
print('Disposable quick-start and dry-run safety checks passed.')
