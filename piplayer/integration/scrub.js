  function makeScrub(inp){
    if(!inp||inp.__scrub)return;inp.__scrub=true;
    var field=inp.closest('.selfield,.eq-pa-option')||inp.parentElement;
    if(field.__scrubField){field=inp;}field.__scrubField=true;field.classList.add('eq-scrub-field');
    inp.classList.add('eq-scrub-input');inp.type='text';inp.inputMode='decimal';
    var g=null, points=[20,25,31,40,50,63,80,100,125,160,200,250,315,400,500,630,800,1000,1250,1600,2000,2500,3150,4000,5000,6300,8000,10000,12500,16000,20000];
    var log=inp.dataset.scrub==='log',step=Number(inp.getAttribute('step'))||1,px=inp.id==='eqHead'?12:inp.id==='qInp'?6:9;
    var min=inp.hasAttribute('min')?Number(inp.getAttribute('min')):-Infinity,max=inp.hasAttribute('max')?Number(inp.getAttribute('max')):Infinity;
    function activate(){if(!g||g.active)return;g.active=true;field.classList.add('active');document.body.classList.add('scrubbing');}
    field.addEventListener('pointerdown',function(e){
      if(g||!e.isPrimary||e.button!==0||inp.disabled)return;
      if(e.target===inp&&document.activeElement===inp)return;
      e.preventDefault();if(document.activeElement instanceof HTMLInputElement)document.activeElement.blur();
      if(!field.isConnected)return;
      g={id:e.pointerId,y:e.clientY,start:Number(inp.value)||0,active:false,changed:false,time:performance.now(),touch:e.pointerType!=="mouse",peak:0};scrubHeld=true;field.setPointerCapture(e.pointerId);
    });
    field.addEventListener('pointermove',function(e){
      if(!g||e.pointerId!==g.id)return;var dy=g.y-e.clientY;
      if(!dy&&!g.active)return;activate();e.preventDefault();
      var mult=e.shiftKey?10:e.altKey?0.1:1,v;
      if(log){v=clamp(g.start*Math.pow(2,dy/75*mult),min,max);if(Math.abs(dy)>=5&&!e.altKey){var p=points.reduce(function(a,b){return Math.abs(Math.log(b/v))<Math.abs(Math.log(a/v))?b:a;});if(Math.abs(Math.log(p/v))<.045)v=p;}}
      else v=g.start+Math.round(dy/px*mult)*step;
      v=clamp(v,min,max);g.peak=Math.max(g.peak,log?Math.abs(Math.log2(Math.max(v,1)/Math.max(g.start,1))):Math.abs(v-g.start));var formatted=v.toFixed(log?0:Math.max(0,(String(step).split('.')[1]||'').length));
      if(Number(inp.value)!==Number(formatted)){inp.value=formatted;g.changed=true;inp.dispatchEvent(new Event('input',{bubbles:true}));}
    });
    function end(e,cancel){
      if(!g||e.pointerId!==g.id)return;
      var old=g;g=null;scrubHeld=false;
      var tap=!cancel&&(!old.changed||(old.touch&&performance.now()-old.time<100&&old.peak<=0.8));
      if((tap||cancel)&&old.changed){inp.value=String(old.start);inp.dispatchEvent(new Event('input',{bubbles:true}));}
      field.classList.remove('active');document.body.classList.remove('scrubbing');
      if(field.hasPointerCapture(e.pointerId))field.releasePointerCapture(e.pointerId);
      if(tap){inp.focus();inp.select();}else if(!cancel&&old.changed)inp.dispatchEvent(new Event('change',{bubbles:true}));
      scheduleLive();
    }
    field.addEventListener('pointerup',function(e){end(e,false);});field.addEventListener('pointercancel',function(e){end(e,true);});field.addEventListener('lostpointercapture',function(e){end(e,true);});
    field.addEventListener('click',function(e){if(e.target!==inp)e.preventDefault();});
    field.addEventListener('contextmenu',function(e){if(document.activeElement!==inp)e.preventDefault();});
    inp.addEventListener('keydown',function(e){if(e.key==='Enter')inp.blur();});
  }
