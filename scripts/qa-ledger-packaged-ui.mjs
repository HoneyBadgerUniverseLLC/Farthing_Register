// Qualification-only runner; uses disposable GitHub-hosted profiles and exact CI packages.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import net from 'node:net';
import {execFileSync, spawn} from 'node:child_process';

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
    if (m.id && pending.has(m.id)) {const {resolve,reject}=pending.get(m.id); pending.delete(m.id); if(m.error)reject(Error(m.error.message)); else resolve(m.result);}
  });
  return {close:()=>ws.close(), send:(method,params={}) => new Promise((resolve,reject) => {
    const id = ++seq;
    pending.set(id,{resolve,reject});
    ws.send(JSON.stringify({id,method,params}));
    setTimeout(()=>{if(pending.delete(id))reject(Error('CDP timeout '+method));},10000).unref();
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
      ui=await evaluate("({title:document.title,text:document.body.innerText.trim(),controls:[...document.querySelectorAll('input,button,a,[role=button]')].filter(x=>x.getBoundingClientRect().width>0&&x.getBoundingClientRect().height>0).length,ready:document.readyState})");
      if(ui.ready==='complete' && ui.text.length>=12 && ui.controls>0) break;
      await delay(1000);
    }
    assert(ui.text.length>=12 && ui.controls>0,'Renderer must show actual visible text and controls');
    const health=await evaluate("fetch('app://honey-ledger/healthz.json').then(async r=>({status:r.status,body:(await r.text()).slice(0,300)}))");
    assert.equal(health.status,200,'Packaged Go backend must answer through app protocol');
    const focused=await evaluate("(()=>{const e=[...document.querySelectorAll('input:not([type=hidden]):not([disabled]),button:not([disabled]),a[href],[tabindex]')].find(x=>x.tabIndex>=0&&x.getBoundingClientRect().width>0&&x.getBoundingClientRect().height>0);if(!e)return false;e.focus();return document.activeElement===e})()");
    assert.equal(focused,true,'Visible UI control must accept focus');
    const input=await evaluate("(()=>{const e=[...document.querySelectorAll('input:not([type=hidden]):not([disabled]):not([readonly])')].find(x=>['text','email','password','search'].includes(x.type)&&x.getBoundingClientRect().width>0&&x.getBoundingClientRect().height>0);if(!e)return false;e.focus();return document.activeElement===e})()");
    if(input){
      await api.send('Input.insertText',{text:'qa-synthetic-232'});
      assert.equal(await evaluate("document.activeElement.value.includes('qa-synthetic-232')"),true,'Renderer accepts synthetic keyboard input');
    }
    const shot=await api.send('Page.captureScreenshot',{format:'png'});
    fs.writeFileSync(path.join(evidence,label+'.png'),Buffer.from(shot.data,'base64'));
    const result={label,candidate:'56ba1f3a802cd48cbc6c116ce4ffeea9414e4870',visibleControls:ui.controls,title:ui.title,health,keyboardInput:input,focused:true};
    fs.writeFileSync(path.join(evidence,label+'.json'),JSON.stringify(result,null,2));
    console.log('PASS packaged real renderer, backend health, visible focus'+(input?', keyboard input':'')+':',JSON.stringify(result));
  } finally {
    if(api) {try {await api.send('Browser.close');} catch{} api.close();}
    if(child.exitCode===null) {child.kill(); await delay(1500);}
    fs.closeSync(fd);
    console.log(fs.readFileSync(log,'utf8').slice(-3500));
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
  const executable=path.join(app,'Contents','MacOS','Honey Ledger');
  assert(fs.existsSync(executable),'Missing application executable');
  await qualify(executable,'dmg');
}else if(platform==='win32'){
  const install=path.join(root,'installed');
  cmd(pick('.exe'),['/S','/D='+install]);
  const exe=find(install,i=>i.isFile()&&i.name==='Honey Ledger.exe');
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
  const deb=path.join(root,'deb');fs.mkdirSync(deb);
  cmd('dpkg-deb',['-x',pick('.deb'),deb]);
  const binary=find(deb,(i,p)=>i.isFile()&&i.name==='honey-ledger'&&p.includes('/opt/'));
  assert(binary,'Missing deb installed program');
  const debSandbox=find(deb,i=>i.isFile()&&i.name==='chrome-sandbox');
  if(debSandbox){cmd('sudo',['chown','root:root',debSandbox]);cmd('sudo',['chmod','4755',debSandbox]);}
  await qualify(binary,'deb-extracted');
}else throw Error('Unsupported host');

