const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const path=require('node:path');
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
(async()=>{
  const nodes=new Map(),calls=[];
  const node=id=>{if(!nodes.has(id))nodes.set(id,{checked:id==="eqLive",classList:{toggle(){},contains(){return false;}},setAttribute(){}});return nodes.get(id);};
  let state={profile:"test.yml",sampleRate:44100,bands:[],revision:"r0",diskRevision:"d0",editable:true,activePreset:"Car",dirty:false};
  const ctx=vm.createContext({document:{getElementById:node,activeElement:null,addEventListener(){}},window:{addEventListener(){}},localStorage:{getItem(){return null;},setItem(){}},setTimeout,clearTimeout,setInterval(){},performance,console,defaultPreset:null,presetSelected:"Car",bypass:"off",CEIL:0,drag:{i:-1},bands:[],logMsg(){},rememberPreset(){}});
  vm.runInContext(fs.readFileSync(path.join(__dirname,'editor.js'),'utf8'),ctx);
  ctx.api=async (p,m,b)=>{calls.push({p,gain:b.gain});await sleep(35);state={...state,activePreset:b.preset||state.activePreset,revision:p==="apply"?String(calls.length):state.revision,dirty:p==="apply"};return state;};
  ctx.base=state;ctx.gain=0;ctx.appliedSignature="0";ctx.signature=()=>String(ctx.gain);ctx.currentIntent=()=>({gain:ctx.gain});ctx.autoSave=true;
  ctx.scrubHeld=true;
  for(let i=1;i<=5;i++){ctx.gain=i;ctx.apply();await sleep(260);}
  assert(calls.filter(x=>x.p==="apply").length>=2);
  assert.equal(calls.some(x=>x.p==="save"),false);
  ctx.scrubHeld=false;ctx.scheduleLive();await sleep(900);
  assert.equal(calls.filter(x=>x.p==="save").length,1);assert.equal(calls.at(-1).p,"save");assert.equal(calls.filter(x=>x.p==="apply").at(-1).gain,5);
  node("eqLive").checked=false;node("eqLive").onchange();
  assert.equal(node("eqReload").hidden,false);
  let count=calls.length;ctx.presetSelected="Other";ctx.apply();await sleep(350);assert.equal(calls.length,count);
  await ctx.submitIntegration(false);assert.equal(ctx.base.activePreset,"Other");
  assert.equal(ctx.draft,false);
  console.log("Live drag, release-only save, manual preset selection and final-value checks passed");
})().catch(e=>{console.error(e);process.exitCode=1;});
