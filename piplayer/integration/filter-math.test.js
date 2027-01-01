const assert=require('node:assert/strict'), fs=require('node:fs'), vm=require('node:vm'), path=require('node:path');
const ctx=vm.createContext({FS:44100,DBMIN:-24,FMIN:20,FMAX:20000,logMin:Math.log10(20),logMax:Math.log10(20000),bands:[],freqPts:[],showGhost:false});
for(const name of ['filter-math.js','filter-import.js','filter-export.js'])vm.runInContext(fs.readFileSync(path.join(__dirname,name),'utf8'),ctx);
for(const sr of [44100,48000,96000]){
 ctx.FS=sr;
 const response=(type,f,gain=0,q=Math.SQRT1_2)=>ctx.magDB(ctx.coeffs({type,freq:1000,gain,q}),f);
 for(const t of ['Highpass','Lowpass','Notch','Bandpass']){
  assert.equal(ctx.hasBandGain(t),false);
  assert.ok(Number.isFinite(response(t,1000)));
  assert.ok(Number.isFinite(response(t,20)));
 }
 for(const t of ['Highpass','Lowpass'])assert.ok(Math.abs(response(t,1000)+3.0103)<0.001);
 assert.ok(response('Highpass',100)<-39);assert.ok(response('Highpass',10000)>-0.01);
 assert.ok(response('Lowpass',100)>-0.01);assert.ok(response('Lowpass',10000)<-39);
 assert.ok(response('Notch',1000)<-120);assert.ok(response('Notch',20)>-0.01);
 assert.ok(Math.abs(response('Bandpass',1000))<0.00001);assert.ok(response('Bandpass',20)<-25);
 assert.ok(Math.abs(response('Peaking',1000,6)-6)<0.0001);
}
ctx.bands=[{type:'Notch',freq:1234,q:12,gain:0}];ctx.graphFrequencies();assert.ok(ctx.freqPts.includes(1234));
for(const [type,tok] of [['Highpass','HPQ'],['Lowpass','LPQ'],['Notch','NO'],['Bandpass','BP']]){
 assert.equal(ctx.expTypeTok(type,'apo'),tok);
 assert.equal(ctx.peqType(`Filter: ON ${tok} Fc 1000 Hz Q 0.707`),type);
 assert.ok(ctx.expJType(type));assert.equal(ctx.expTypeTok(type,'autoeq'),null);
}
assert.equal(ctx.peqType('Filter: ON AP Fc 1000 Hz'),null);
console.log('Filter response, exact notch centers and APO mappings passed at 44.1, 48 and 96 kHz.');
