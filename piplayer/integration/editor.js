  // Integration adapter: scoped requests only, never a browser-to-engine connection.
  var base=null, busy=false, stale=false, draft=false, liveTimer=null, appliedSignature=null, autoSave=false, savePending=false, lastEdit=0, scrubHeld=false;
  var ui=function(id){return document.getElementById(id);};
  function api(path,method,body){
    var options={method:method||"GET",cache:"no-store",headers:{"X-Camilla-EQ":"1"}};
    if(body!==undefined){options.headers["Content-Type"]="application/json";options.body=JSON.stringify(body);}
    return fetch("api/"+path,options).then(async function(r){var v=await r.json();if(!r.ok){var e=new Error(v.error||"Request failed");e.status=r.status;throw e;}return v;});
  }
  function message(s){if(s)logMsg("warn","EQ",s); }
  function paintBypassIcon(){
    var btn=ui("bypEqBtn"),paused=bypass==="eq";
    btn.querySelector("path").setAttribute("d",paused?"M320-200v-560l440 280-440 280Zm80-280Zm0 134 210-134-210-134v268Z":"M520-200v-560h240v560H520Zm-320 0v-560h240v560H200Zm400-80h80v-400h-80v400Zm-320 0h80v-400h-80v400Zm0-400v400-400Zm320 0v400-400Z");
    btn.setAttribute("aria-pressed",String(paused));btn.title=paused?"Resume EQ":"Pause EQ (bypass EQ bands)";btn.setAttribute("aria-label",btn.title);
  }
  function paintIntegration(){
    var live=ui("eqLive").checked&&!stale;
    ui("eqReload").hidden=live;
    ui("eqAutoSave").hidden=!live;
    ui("eqAutoSave").setAttribute("aria-pressed",String(autoSave));
    ui("eqAutoSave").classList.toggle("on",autoSave);
    ui("eqAutoSave").disabled=!base||!base.editable||stale;
    if(defaultPreset)paintPresetControls();
    var ok=base&&base.editable&&!stale&&!busy;
    ui("eqApply").disabled=!ok||!draft;ui("saveBtn").disabled=!ok||draft||!base.diskRevision||base.dirty===false;
    ui("eqReload").disabled=busy;ui("eqLive").disabled=!base||!base.editable||stale;
    ui("eqProfile").textContent=base?base.profile.split(/[\\/]/).pop()+" · "+(base.sampleRate/1000)+" kHz":"No active profile";
    var diskState=stale?"Conflict":draft?"Apply changes first":base?(base.dirty===null?"Disk state unknown":base.dirty?"Unsaved DSP configuration":"Saved to disk"):"Offline";
    ui("saveBtn").title="Save active DSP configuration to disk · "+diskState;
    ui("eqProfile").title=diskState;
    document.getElementById("saveBtn").classList.toggle("dirty",!!(base&&base.dirty));
  }
  function currentIntent(){
    if(biquadStacks.length)throw new Error("Raw coefficient imports are not supported by this integration yet. Remove them or use Advanced DSP.");
    var used={},known=new Set(base.bands.map(function(b){return b.id;}));
    var list=bands.map(function(b){var id=b.id&&known.has(b.id)&&!used[b.id]?b.id:"";if(id)used[id]=true;return {id:id,type:b.type,freq:+b.freq,gain:hasBandGain(b.type)?+b.gain:0,q:+b.q,on:b.on!==false&&bypass!=="eq"};});
    if(!list.length)list=[{id:"",type:"Peaking",freq:1000,gain:0,q:1,on:false}];
    var pa=preampOf(Object.assign({},srcA(),{headroom:eqHeadroom}),enabled(bands));
    if(!preampAuto)pa=preampManual; // preserve exact manual gain, not the upstream half-dB rounding
    if(levelMatch&&active==="B"&&slots.A&&bypass==="off"){
      var correction=clamp(levelOf(slots.A,false)-levelOf(srcA(),false),-12,6);
      // Avoid compensating broad attenuation with a large or clipping boost.
      if(correction>0)correction=Math.min(correction,Math.max(0,CEIL-pa-peakCombined(enabled(bands),[])),Math.max(0,12-pa));
      pa+=correction;
    }
    return {revision:base.revision,profile:base.profile,diskRevision:base.diskRevision,bands:list,preamp:Math.round(pa*1000)/1000};
  }
  function signature(){try{var v=currentIntent();delete v.revision;delete v.profile;delete v.diskRevision;return JSON.stringify(v);}catch(e){return "invalid:"+bandSig();}}
  function adopt(v){
    base=v;stale=false;hasLoaded=true;wsReady=!!v.editable;
    FS=v.sampleRate>1000?v.sampleRate:44100;FMAX=Math.min(20000,FS/2-1);logMax=Math.log10(FMAX);
    freqPts=[];peakFreqs=[];for(var i=0;i<=240;i++)freqPts.push(Math.pow(10,logMin+(logMax-logMin)*i/240));for(var i=0;i<=2000;i++)peakFreqs.push(Math.pow(10,logMin+(logMax-logMin)*i/2000));
    liveDevices={samplerate:FS};bands=v.bands.map(function(b){return Object.assign({},b);});
    selected=nextSelection(selected,bands.length);active="A";bypass="off";eqHeadroom=0.3;preampAuto=false;preampManual=v.preamp;limiterOn=false;loudOn=false;xfOn=false;guardOn=false;safeStartOn=false;biquadStacks=[];levelMatch=false;
    preampAuto=Math.abs(preampOf(Object.assign({},srcA(),{preampAuto:true}),enabled(bands))-v.preamp)<0.001;
    slots.A=JSON.parse(JSON.stringify(stateObj()));slots.B=JSON.parse(JSON.stringify(slots.A));history=[snap()];hptr=0;window.__preset=v.activePreset||"Default";window.__presetSig=bandSig();
    paintPa();ui("preampInp").value=preampManual;paintLimSw();updateCompareUI();paintBypassIcon();ui("matchBtn").classList.remove("on");render();
    appliedSignature=signature();draft=false;savePending=false;setStatus(v.editable);ui("statusText").textContent=v.preview?"Preview":v.editable?"DSP connected":"Read only";
    message(v.editable?"":v.reason||"");paintIntegration();resetPresets();
  }
  function connect(){reloadIntegration(false);}
  async function reloadIntegration(ask){
    if(busy)return;if(ask&&draft&&!confirm("Discard the unapplied EQ draft and load the active profile?"))return;
    clearTimeout(liveTimer);liveTimer=null;busy=true;paintIntegration();
    try{adopt(await api("config"));}catch(e){setStatus(false);stale=true;wsReady=false;message(e.message);}
    finally{busy=false;paintIntegration();}
  }
  function editingGesture(){
    var el=document.activeElement;
    return scrubHeld||(typeof drag!=="undefined"&&drag.i>=0)||(el&&el.classList.contains("eq-scrub-input"));
  }
  function scheduleLive(){
    if(liveTimer!==null||!ui("eqLive").checked||stale||busy||!base||!base.editable)return;
    if(draft){
      liveTimer=setTimeout(function(){liveTimer=null;if(ui("eqLive").checked)submitIntegration(false);},50);
    }else if(autoSave&&savePending&&!editingGesture()){
      liveTimer=setTimeout(function(){
        liveTimer=null;
        if(draft||busy||editingGesture()||!ui("eqLive").checked||!autoSave){scheduleLive();return;}
        if(performance.now()-lastEdit<245){scheduleLive();return;}
        if(base.diskRevision&&base.dirty!==false)submitIntegration(true);
        else savePending=false;
      },Math.max(0,250-(performance.now()-lastEdit)));
    }
  }
  function apply(){
    if(!base||!base.editable||stale)return;
    window.__bypass=bypass;window.__ceil=CEIL;window.__limOn=false;window.__preset=presetSelected;
    draft=signature()!==appliedSignature||presetSelected!==base.activePreset;
    if(draft&&ui("eqLive").checked&&autoSave){savePending=true;lastEdit=performance.now();}
    paintIntegration();scheduleLive();
  }
  function sendConfig(){apply();}
  function save(){submitIntegration(true);}
  async function submitIntegration(saving){
    if(busy||stale||!base||!base.editable||saving&&draft||!saving&&!draft)return;
    clearTimeout(liveTimer);liveTimer=null;var intent;
    try{intent=currentIntent();}catch(e){message(e.message);ui("eqLive").checked=false;return;}
    busy=true;paintIntegration();var submitted=signature(), submittedPreset=presetSelected;
    if(!saving)intent.preset=submittedPreset;
    try{
      var v=await api(saving?"save":"apply","POST",intent);
      var unchanged=signature()===submitted&&presetSelected===submittedPreset;
      base=v;
      if(!saving){
        if(unchanged&&bands.length===v.bands.length)bands.forEach(function(b,i){b.id=v.bands[i].id;});
        // Bypass preserves the draft's per-band enabled flags so toggling it restores them.
        appliedSignature=unchanged?signature():submitted;
        draft=signature()!==appliedSignature||presetSelected!==base.activePreset;
        rememberPreset(v.activePreset);
      }
      if(saving){draft=signature()!==appliedSignature||presetSelected!==base.activePreset;savePending=draft;}
      message("");
      if(saving||!editingGesture())logMsg("success",saving?"Save":"DSP",saving?"Active profile saved.":"Live EQ accepted.");
    }catch(e){
      if(e.status===429){message(e.message+" Try again shortly.");}
      else{stale=true;wsReady=false;ui("eqLive").checked=false;message(e.message+" Reload to reconcile the active profile before retrying.");}

    }
    finally{
      // The backend throttles writes to 200 ms. Keep controls locked through that
      // window so an immediate Apply -> Save or another edit cannot hit the limit.
      await new Promise(function(resolve){setTimeout(resolve,220);});
      busy=false;paintIntegration();scheduleLive();
    }
  }
  async function checkProfile(){
    if(!base||busy||stale||document.hidden)return;
    try{var expected=base;var v=await api("config");if(busy||base!==expected)return;if(v.revision!==base.revision||v.profile!==base.profile||v.diskRevision!==base.diskRevision||v.activePreset!==base.activePreset){if(draft){stale=true;wsReady=false;ui("eqLive").checked=false;message("Profile changed outside this editor. Draft retained; export it or reload.");paintIntegration();}else adopt(v);}else{base.dirty=v.dirty;paintIntegration();}}
    catch(e){stale=true;wsReady=false;ui("eqLive").checked=false;message("Connection lost. Reload before applying.");paintIntegration();}
  }
  ui("eqApply").onclick=function(){submitIntegration(false);};ui("eqReload").onclick=function(){reloadIntegration(true);};ui("eqLive").onchange=function(){clearTimeout(liveTimer);liveTimer=null;if(!this.checked)savePending=false;else if(autoSave&&draft){savePending=true;lastEdit=performance.now();}paintIntegration();scheduleLive();};
  try{autoSave=localStorage.getItem("camcoreeq.autoSave")==="true";}catch(e){}
  ui("eqAutoSave").onclick=function(){
    autoSave=!autoSave;
    try{localStorage.setItem("camcoreeq.autoSave",String(autoSave));}catch(e){}
    if(!autoSave)savePending=false;else if(draft){savePending=true;lastEdit=performance.now();}
    paintIntegration();scheduleLive();
  };
  document.addEventListener("focusout",function(){setTimeout(scheduleLive,0);});
  setInterval(checkProfile,6000);
  window.addEventListener("beforeunload",function(e){if(draft){e.preventDefault();e.returnValue="";}});
