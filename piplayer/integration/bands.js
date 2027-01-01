  function nextSelection(i,count){return count?Math.max(0,Math.min(i,count-1)):-1;}
  function addBand(freq,gain,type){
    bands.push({type:type||"Peaking",freq:clamp(freq||1000,FMIN,FMAX),gain:0,q:1.4,on:true});
    selected=nextSelection(selected,bands.length);commit();render();apply();setDirty(true);
  }
  function delBand(i){
    if(i<0||i>=bands.length)return;
    bands.splice(i,1);
    selected=nextSelection(selected-(i<selected?1:0),bands.length);
    commit();render();apply();setDirty(true);
  }
  function clearAll(){bands=[];selected=-1;commit();render();apply();setDirty(true);}
