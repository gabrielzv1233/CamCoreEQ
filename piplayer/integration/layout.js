  function layoutMeter(){
    var meter=document.getElementById("meterBox");if(!meter)return;
    var mobile=window.matchMedia("(max-width:700px)").matches;
    meter.hidden=mobile;
  }
  function sizeMeter(){
    layoutMeter();var mb=document.getElementById("meterBox");if(!mb||!host.clientWidth)return;
    var mobile=mb.hidden,scale=host.clientWidth/VW;
    mb.style.marginTop=mobile?"0":(mT*scale).toFixed(1)+"px";
    mb.style.height=mobile?"":(pH*scale).toFixed(1)+"px";
    mb.style.width=mobile?"":"65px";
    var ind=mobile?0:mb.offsetWidth+5+mL*scale,mrPx=mobile?0:mR*scale;
    var lg=document.getElementById("legend");if(lg)lg.style.paddingLeft=ind+"px";
    document.querySelectorAll(".sel,#cmpRow").forEach(function(e){e.style.paddingLeft=ind+"px";e.style.paddingRight=mrPx+"px";});
    var lr=document.getElementById("legendRow");if(lr){
      var meters=lr.querySelector(".eq-mobile-meters"),spacer=lr.querySelector(".spacer"),clear=document.getElementById("clearBtn"),add=document.getElementById("addBtn");
      if(meters&&spacer&&clear&&add){
        if(mobile&&clear.nextElementSibling!==meters){lr.append(clear,meters,add,spacer);}
        if(!mobile&&meters.nextElementSibling!==spacer){lr.append(meters,spacer,add,clear);}
        spacer.style.display=mobile?"none":"";
      }
      lr.style.justifyContent=mobile?"center":"";
      lr.style.flexWrap=mobile?"nowrap":"";
      var plot=host.querySelector("svg > rect"),row=lr.getBoundingClientRect(),graph=host.getBoundingClientRect(),rect=plot?plot.getBoundingClientRect():null;
      lr.style.paddingLeft=mobile?Math.max(0,(rect?rect.left:graph.left+mL*scale)-row.left)+"px":"0px";
      lr.style.paddingRight=mobile?Math.max(0,row.right-(rect?rect.right:graph.right-mR*scale))+"px":mrPx+"px";
      lr.style.marginBottom="0px";
    }
    var hb=document.getElementById("helpBtn"),hp=document.getElementById("helpPop");
    if(hb){hb.style.top=(mT*scale+8)+"px";hb.style.right=(mR*scale+8)+"px";}
    if(hp){hp.style.top=(mT*scale+38)+"px";hp.style.right=(mR*scale+8)+"px";}
  }
