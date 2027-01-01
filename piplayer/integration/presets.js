  var savedPresets=[], defaultPreset=null, presetSelected="Default", presetEpoch=0, presetListEpoch=0;
  function factoryName(n){return String(n).trim().toLowerCase()==="default";}
  function rememberPreset(name){try{localStorage.setItem("camcoreeq.activePreset",name);localStorage.removeItem("camcoreeq.lastPreset");}catch(e){}}
  function clonePreset(o){return JSON.parse(JSON.stringify(o));}
  function presetPayload(){var o=clonePreset(stateObj());o.bands.forEach(function(b){delete b.id;});return o;}
  function paintPresetControls(){
    var exists=savedPresets.includes(presetSelected),locked=!defaultPreset||busy||stale;
    ui("presetSaveBtn").disabled=locked||!exists||factoryName(presetSelected);
    ui("presetSaveAsBtn").disabled=locked;
    ui("presetRenameBtn").disabled=locked||!exists;
    ui("presetDelBtn").disabled=locked||!exists;
    ui("presetSel").disabled=!defaultPreset||stale||!base||!base.editable;
  }
  function showPresetOptions(name){
    var s=ui("presetSel");s.replaceChildren();
    s.add(new Option("Default","Default"));
    savedPresets.filter(function(n){return !factoryName(n);}).forEach(function(n){s.add(new Option(n,n));});
    s.value=Array.from(s.options).some(function(o){return o.value===name;})?name:"Default";
    presetSelected=s.value;window.__preset=presetSelected;paintPresetControls();
  }
  async function refreshPresets(name){
    var ticket=++presetListEpoch,epoch=presetEpoch;
    try{
      var list=await api("presets");if(ticket!==presetListEpoch)return;
      savedPresets=Array.isArray(list)?list.filter(function(n){return typeof n==="string"&&n&&!factoryName(n);}):[];
      showPresetOptions(epoch===presetEpoch?name:presetSelected);
    }catch(e){if(ticket===presetListEpoch)message(e.message);}
  }
  function resetPresets(){
    ++presetEpoch;
    defaultPreset={v:1,preampAuto:true,preampManual:0,headroom:0.3,limiterOn:false,biquadStacks:[]};
    defaultPreset.bands=[31,80,200,500,1250,3150,8000,16000].map(function(f){return {type:"Peaking",freq:Math.round(FMAX<16000?f*FMAX/16000:f),gain:0,q:1.4,on:true};});
    // Show the server-selected name even when the live EQ has unsaved edits.
    presetSelected=base.activePreset||"Default";
    rememberPreset(presetSelected);
    if(presetSelected!=="Default"&&!savedPresets.includes(presetSelected))savedPresets.push(presetSelected);
    showPresetOptions(presetSelected);refreshPresets(presetSelected);
  }
  async function loadPreset(name){
    if(!defaultPreset)return;
    var ticket=++presetEpoch, prior=presetSelected;
    try{
      var o=name==="Default"?clonePreset(defaultPreset):await api("presets?name="+encodeURIComponent(name));
      if(ticket!==presetEpoch)return;
      if(!o||!Array.isArray(o.bands))throw new Error("Invalid EQ preset");
      loadState(o);
      bands.forEach(function(b){delete b.id;});
      limiterOn=false;slots[active]=clonePreset(stateObj());history=[snap()];hptr=0;
      presetSelected=name;ui("presetSel").value=name;window.__preset=name;window.__presetSig=bandSig();
      paintPresetControls();render();apply();
    }catch(e){if(ticket===presetEpoch){ui("presetSel").value=prior;message(e.message);}}
  }
  async function savePreset(name){
    if(factoryName(name)){message("Default is protected. Use Save As with another name.");return;}
    var epoch=++presetEpoch,sig=bandSig();
    try{
      await api("presets?name="+encodeURIComponent(name),"POST",presetPayload());
      if(epoch!==presetEpoch)return;
      if(!savedPresets.includes(name))savedPresets.push(name);
      showPresetOptions(name);window.__presetSig=sig;
      apply();await refreshPresets(name);
    }catch(e){message(e.message);}
  }
  async function renamePreset(oldName,newName){
    if(factoryName(oldName)||factoryName(newName)){message("Default is protected.");return;}
    try{
      var v=await api("presets?name="+encodeURIComponent(oldName),"PATCH",{name:newName});
      base.activePreset=v.activePreset;rememberPreset(v.activePreset);
      await refreshPresets(newName);apply();
    }catch(e){message(e.message);await refreshPresets(oldName);}
  }
  ui("presetSel").onchange=function(){loadPreset(this.value);};
  ui("presetSaveBtn").onclick=function(){if(presetSelected)savePreset(presetSelected);};
  ui("presetSaveAsBtn").onclick=function(){var n=prompt("Preset name:","");if(n===null||!(n=n.trim()))return;if(savedPresets.includes(n)&&!confirm("Overwrite '"+n+"'?"))return;savePreset(n);};
  ui("presetRenameBtn").onclick=function(){var oldName=presetSelected,n=prompt("Rename preset:",oldName);if(n===null||!(n=n.trim())||n===oldName)return;if(savedPresets.includes(n)&&!confirm("Overwrite '"+n+"'?"))return;renamePreset(oldName,n);};
  ui("presetDelBtn").onclick=async function(){
    var n=presetSelected;if(!savedPresets.includes(n)||!confirm("Delete preset '"+n+"'?"))return;
    try{
      var v=await api("presets?name="+encodeURIComponent(n),"DELETE");
      base.activePreset=v.activePreset;rememberPreset(v.activePreset);
      await refreshPresets("Default");await loadPreset("Default");
    }catch(e){message(e.message);}
  };
