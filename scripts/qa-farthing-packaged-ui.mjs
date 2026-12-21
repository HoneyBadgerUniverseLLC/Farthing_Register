// Qualification-only runner; uses disposable GitHub-hosted profiles and exact CI packages.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import net from 'node:net';
import {execFileSync, spawn} from 'node:child_process';

assert.equal(process.env.GITHUB_ACTIONS,'true','Disposable hosted runner only');
const evidence = path.resolve('qa-evidence');
fs.mkdirSync(evidence, {recursive: true});
const root = fs.mkdtempSync(path.join(process.env.RUNNER_TEMP || os.tmpdir(), 'ledger-qa-'));
const artifact = path.resolve(process.argv[2]);
const platform = process.platform;
const files = fs.readdirSync(artifact);
console.log('Exact artifact files:', files.join(', '));
const pick = ext => {
  const matches = files.filter(f => f.endsWith(ext) && f.includes('2.3.2'));
  assert.equal(matches.length, 1, 'Expected one versioned ' + ext + ' package');
  return path.join(artifact, matches[0]);
};
const cmd = (exe, args, cwd = root) => execFileSync(exe, args, {cwd, timeout: 180000, stdio: 'inherit'});
const find = (dir, predicate) => {
  for (const item of fs.readdirSync(dir, {withFileTypes:true})) {
    const p = path.join(dir, item.name);
    if (predicate(item, p)) return p;
    if (item.isDirectory()) { const result = find(p, predicate); if (result) return result; }
  }
  return null;
};
const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
async function port() {
  const server = net.createServer();
  await new Promise(resolve => server.listen(0,'127.0.0.1',resolve));
  const p = server.address().port;
  await new Promise(resolve => server.close(resolve));
  return p;
}
async function cdp(url) {
  const ws = new WebSocket(url);
  await new Promise((resolve,reject) => {ws.addEventListener('open',resolve,{once:true}); ws.addEventListener('error',reject,{once:true});});
  let seq = 0;
  const pending = new Map();
  ws.addEventListener('message', e => {
    const m = JSON.parse(e.data);
    if (m.id && pending.has(m.id)) {const {resolve,reject,timer}=pending.get(m.id); clearTimeout(timer); pending.delete(m.id); if(m.error)reject(Error(m.error.message)); else resolve(m.result);}
  });
  ws.addEventListener('close', () => {for(const p of pending.values()){clearTimeout(p.timer);p.reject(Error('CDP socket closed'));}pending.clear();});
  return {close:()=>{if(ws.readyState===WebSocket.OPEN)ws.close();}, send:(method,params={}) => new Promise((resolve,reject) => {
    const id = ++seq;
    const timer=setTimeout(()=>{if(pending.delete(id))reject(Error('CDP timeout '+method));},10000);
    pending.set(id,{resolve,reject,timer});
    ws.send(JSON.stringify({id,method,params}));
  })};
}
async function qualify(binary, label) {
  const profile = path.join(root,'profile-'+label);
  fs.mkdirSync(profile);
  const log = path.join(evidence,label+'.log');
  const fd = fs.openSync(log,'w');
  const portNumber = await port();
  const args = ['--user-data-dir='+profile, '--remote-debugging-address=127.0.0.1', '--remote-debugging-port='+portNumber];
  const child = spawn(binary,args,{cwd:root,stdio:['ignore',fd,fd],env:{...process.env}});
  let api;
  let failure;
  child.on('error', error => {failure=error;});
  try {
    let target;
    for (let i=0;i<90;i++) {
      if (failure) throw failure;
      if (child.exitCode !== null) throw Error('App exited: '+child.exitCode);
      try {
        const targets=await fetch('http://127.0.0.1:'+portNumber+'/json/list').then(r=>r.json());
        target=targets.find(t=>t.type==='page' && t.url.startsWith('app://honey-ledger/'));
        if (target) break;
      } catch {}
      await delay(1000);
    }
    assert(target,'Packaged Electron renderer did not open');
    api=await cdp(target.webSocketDebuggerUrl);
    const evaluate = async expression => {
      const r=await api.send('Runtime.evaluate',{expression,awaitPromise:true,returnByValue:true});
      if(r.exceptionDetails) throw Error(JSON.stringify(r.exceptionDetails));
      return r.result.value;
    };
    let ui;
    for(let i=0;i<30;i++){
      ui=await evaluate("({title:document.title,text:(document.body?.innerText||'').trim(),controls:[...document.querySelectorAll('input,button,a,[role=button]')].filter(x=>x.getBoundingClientRect().width>0&&x.getBoundingClientRect().height>0).length,ready:document.readyState})");
      if(ui.ready==='complete' && ui.text.length>=12 && ui.controls>0) break;
      await delay(1000);
    }
    assert(ui.text.length>=12 && ui.controls>0,'Renderer must show actual visible text and controls');
    assert.equal(ui.title,'Farthing Register','Rebranded renderer title');
    const health=await evaluate("fetch('app://honey-ledger/healthz.json').then(async r=>({status:r.status,body:(await r.text()).slice(0,300)}))");
    assert.equal(health.status,200,'Packaged Go backend must answer through app protocol');
    const body=JSON.parse(health.body);
    assert.deepEqual(body.result,{commit:'0349bd0',status:'ok',version:'2.3.2'});
    assert.equal(body.success,true);
    assert(fs.existsSync(path.join(profile,'conf','honey-ledger.ini')),'Backend must use the isolated synthetic profile');
    const focused=await evaluate("(()=>{const e=[...document.querySelectorAll('input:not([type=hidden]):not([disabled]),button:not([disabled]),a[href],[tabindex]')].find(x=>x.tabIndex>=0&&x.getBoundingClientRect().width>0&&x.getBoundingClientRect().height>0);if(!e)return false;e.focus();return document.activeElement===e})()");
    assert.equal(focused,true,'Visible UI control must accept focus');
    async function until(expression,label,seconds=25){
      for(let i=0;i<seconds;i++){if(await evaluate(expression))return; await delay(1000);}
      throw Error(label);
    }
    const clicked=await evaluate("(()=>{const a=[...document.querySelectorAll('a[href]')].find(e=>e.getAttribute('href').includes('/account/list')&&e.getBoundingClientRect().width>0);if(!a)return false;a.click();return true})()");
    assert(clicked,'Visible Accounts navigation link');
    await until("location.hash.includes('/account/list') && (document.body?.innerText||'').includes('Account List')",'Account List view did not open');
    const clickedAdd=await evaluate("(()=>{const b=[...document.querySelectorAll('button')].find(e=>e.innerText.trim()==='Add'&&!e.disabled&&e.getBoundingClientRect().width>0);if(!b)return false;b.click();return true})()");
    assert(clickedAdd,'Visible Account List Add button');
    const nameField="[...document.querySelectorAll('input')].find(e=>e.placeholder==='Your account name'&&e.getBoundingClientRect().width>0)";
    await until("!!("+nameField+")",'Account form not shown');
    assert(await evaluate("(()=>{const e="+nameField+";e.focus();return document.activeElement===e})()"),'Synthetic account name field accepts focus');
    await api.send('Input.insertText',{text:'QA Synthetic Farthing 232'});
    assert(await evaluate("document.activeElement.value==='QA Synthetic Farthing 232'"),'Synthetic keyboard input');
    const buttonExpr="(()=>{const input="+nameField+";const dialog=input?.closest('[role=dialog]')||input?.closest('.v-card');return [...(dialog?.querySelectorAll('button')||[])].find(e=>e.innerText.trim()==='Add'&&!e.disabled)})()";
    await until("!!("+buttonExpr+")",'Account form never became valid');
    assert(await evaluate("(()=>{const b="+buttonExpr+";if(!b)return false;b.click();return true})()"),'Submit synthetic account');
    await until("(document.body?.innerText||'').includes('QA Synthetic Farthing 232') && !("+nameField+")",'Saved synthetic account not visible');
    await api.send('Page.reload');
    await until("(document.body?.innerText||'').includes('QA Synthetic Farthing 232')",'Synthetic account did not survive renderer reload');
    const input=true;
    const shot=await api.send('Page.captureScreenshot',{format:'png'});
    fs.writeFileSync(path.join(evidence,label+'.png'),Buffer.from(shot.data,'base64'));
    const result={label,candidate:'0349bd08e59f65f6ed3dcb44255d597d38d314f8',visibleControls:ui.controls,title:ui.title,health,keyboardInput:input,focused:true};
    fs.writeFileSync(path.join(evidence,label+'.json'),JSON.stringify(result,null,2));
    console.log('PASS packaged real renderer, backend health, visible focus'+(input?', keyboard input':'')+':',JSON.stringify(result));
  } finally {
    if(api) {try {await api.send('Browser.close');} catch{} api.close();}
    for(let i=0;i<12&&child.exitCode===null&&child.signalCode===null;i++) await delay(500);
    const exited=child.exitCode!==null||child.signalCode!==null;
    if(!exited) {child.kill(); await delay(1500);}
    fs.closeSync(fd);
    const output=fs.readFileSync(log,'utf8');
    console.log(output.slice(-3500));
    assert(exited,'Packaged app did not exit after normal closure');
    const backendPort=output.match(/Backend port: (\d+)/)?.[1];
    if(backendPort){
      let alive=false;
      try{await fetch('http://127.0.0.1:'+backendPort+'/healthz.json',{signal:AbortSignal.timeout(1500)});alive=true;}catch{}
      assert(!alive,'Child backend left running after app quit');
    }
  }
}
if(platform==='darwin'){
  const mount=path.join(root,'mounted');
  fs.mkdirSync(mount);
  cmd('hdiutil',['attach','-readonly','-nobrowse','-mountpoint',mount,pick('.dmg')]);
  let app;
  try{
    const src=find(mount,i=>i.isDirectory() && i.name.endsWith('.app'));
    assert(src,'DMG contained no application');
    app=path.join(root,path.basename(src));
    cmd('ditto',[src,app]);
  }finally{cmd('hdiutil',['detach',mount]);}
  const executable=path.join(app,'Contents','MacOS','Farthing Register');
  assert(fs.existsSync(executable),'Missing application executable');
  await qualify(executable,'dmg');
}else if(platform==='win32'){
  const install=path.join(root,'installed');
  cmd(pick('.exe'),['/S','/D='+install]);
  const exe=find(install,i=>i.isFile()&&i.name==='Farthing Register.exe');
  assert(exe,'Missing installed application executable');
  await qualify(exe,'nsis');
}else if(platform==='linux'){
  const image=pick('.AppImage');
  fs.chmodSync(image,0o755);
  const unpack=path.join(root,'appimage');
  fs.mkdirSync(unpack);
  cmd(image,['--appimage-extract'],unpack);
  const executable=path.join(unpack,'squashfs-root','AppRun');
  assert(fs.existsSync(executable));
  // Normal SUID sandbox setup on isolated hosted runner; never disable Chromium sandbox.
  const sandbox=find(path.join(unpack,'squashfs-root'),i=>i.isFile()&&i.name==='chrome-sandbox');
  if(sandbox){cmd('sudo',['chown','root:root',sandbox]);cmd('sudo',['chmod','4755',sandbox]);}
  await qualify(executable,'appimage-extracted');
  // Test a real Debian installation on the disposable GitHub-hosted runner only.
  assert.equal(process.env.GITHUB_ACTIONS,'true','Never install into an engineering host');
  const debPackage=pick('.deb');
  cmd('sudo',['apt-get','install','-y',debPackage]);
  const packageName=execFileSync('dpkg-deb',['--field',debPackage,'Package'],{encoding:'utf8'}).trim();
  const installed=execFileSync('dpkg-query',['-L',packageName],{encoding:'utf8'}).split(/\r?\n/);
  const desktopEntry=installed.find(p=>p.endsWith('.desktop')&&p.startsWith('/usr/share/applications/'));
  assert(desktopEntry,'Installed package did not register desktop launcher');
  const execLine=fs.readFileSync(desktopEntry,'utf8').split(/\r?\n/).find(line=>line.startsWith('Exec='));
  const match=execLine?.match(/^Exec=(?:"([^"]+)"|(\S+))/);
  assert(match,'Could not resolve installed desktop entry executable');
  let binary=match[1]||match[2];
  if(!path.isAbsolute(binary)) binary=installed.find(p=>p.startsWith('/opt/')&&path.basename(p)===binary&&!p.includes('/resources/'));
  assert(binary&&binary.startsWith('/opt/')&&!binary.includes('/resources/')&&fs.existsSync(binary),'Installed desktop entry must resolve to the Electron executable, not its backend');
  await qualify(binary,'deb-installed');
}else throw Error('Unsupported host');
