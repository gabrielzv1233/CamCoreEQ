(function(){
  var busy=false,display=[-48,-48],hold=[-48,-48],holdAt=[0,0],last=0,lastClip=null,clipAt=0;
  function pct(n){return Math.max(0,Math.min(100,(n+48)/48*100));}
  function renderLevels(levels,clipped){
    var now=Date.now(),dt=Math.min(300,now-(last||now));last=now;
    if(Number.isFinite(clipped)){if(lastClip!==null&&clipped>lastClip)clipAt=now;lastClip=clipped;}
    else{lastClip=null;clipAt=0;}
    var clipping=now-clipAt<1000;
    ["mClip","eqMeterClip"].forEach(function(id){var e=document.getElementById(id);e.textContent=clipping?"CLIP":"–";e.classList.toggle("on",clipping);e.title=Number.isFinite(clipped)?(clipping?"Clipping detected":"No recent clipping") : "Clipping status unavailable";});
    ["L","R"].forEach(function(side,i){
      var n=levels[i],valid=Number.isFinite(n),e=document.getElementById("mf"+side),h=document.getElementById("mh"+side),bar=document.getElementById("eqMeter"+side),mh=document.getElementById("eqMeterHold"+side);
      if(valid){n=Math.max(-48,Math.min(0,n));display[i]=Math.max(n,display[i]-0.02*dt);if(display[i]>=hold[i]){hold[i]=display[i];holdAt[i]=now;}else if(now-holdAt[i]>1300){hold[i]=Math.max(display[i],hold[i]-0.012*dt);}}
      else{display[i]=hold[i]=-48;}
      var level=pct(display[i])+"%",peak=pct(hold[i])+"%",color=clipping?"var(--red)":display[i]>=-6?"var(--amber)":"var(--green)";
      e.style.setProperty("--level",level);e.style.background=color;bar.style.width=level;bar.style.background=color;
      if(h){h.style.bottom=peak;h.style.opacity=hold[i]>-48?"1":"0";}mh.style.left=peak;mh.style.opacity=hold[i]>-48?"1":"0";
      var track=bar.parentElement;track.title=valid?(levels[i]<=-72?"Silence":levels[i].toFixed(1)+" dBFS"):"Level unavailable";
      if(valid)track.setAttribute("aria-valuenow",String(n));else track.removeAttribute("aria-valuenow");track.setAttribute("aria-valuetext",track.title);
    });
  }
  async function poll(){
    if(document.hidden||busy)return;busy=true;
    try{var r=await fetch("api/levels",{cache:"no-store"});if(!r.ok)throw Error("unavailable");var v=await r.json();renderLevels(Array.isArray(v.levels)?v.levels:[null,null],v.clipped);}
    catch(e){renderLevels([null,null],null);}
    finally{busy=false;}
  }
  setInterval(poll,200);poll();
})();
