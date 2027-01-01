  function hasBandGain(t){return t==="Peaking"||t==="Lowshelf"||t==="Highshelf";}
  function bandLabel(t){return ({Peaking:"Peaking",Lowshelf:"Low shelf",Highshelf:"High shelf",Highpass:"High-pass",Lowpass:"Low-pass",Notch:"Notch",Bandpass:"Band-pass"})[t]||t;}
  // Q-based CamillaDSP 4.1.3 second-order biquads.
  function coeffs(b){
    var A=Math.pow(10,(b.gain||0)/40),w0=2*Math.PI*b.freq/FS,cw=Math.cos(w0),sw=Math.sin(w0),al=sw/(2*b.q),B={},sq=2*Math.sqrt(A)*al;
    if(b.type==="Peaking"){B.b0=1+al*A;B.b1=-2*cw;B.b2=1-al*A;B.a0=1+al/A;B.a1=-2*cw;B.a2=1-al/A;}
    else if(b.type==="Lowshelf"){B.b0=A*((A+1)-(A-1)*cw+sq);B.b1=2*A*((A-1)-(A+1)*cw);B.b2=A*((A+1)-(A-1)*cw-sq);B.a0=(A+1)+(A-1)*cw+sq;B.a1=-2*((A-1)+(A+1)*cw);B.a2=(A+1)+(A-1)*cw-sq;}
    else if(b.type==="Highshelf"){B.b0=A*((A+1)+(A-1)*cw+sq);B.b1=-2*A*((A-1)+(A+1)*cw);B.b2=A*((A+1)+(A-1)*cw-sq);B.a0=(A+1)-(A-1)*cw+sq;B.a1=2*((A-1)-(A+1)*cw);B.a2=(A+1)-(A-1)*cw-sq;}
    else{
      B.a0=1+al;B.a1=-2*cw;B.a2=1-al;
      if(b.type==="Highpass"){B.b0=B.b2=(1+cw)/2;B.b1=-(1+cw);}
      else if(b.type==="Lowpass"){B.b0=B.b2=(1-cw)/2;B.b1=1-cw;}
      else if(b.type==="Notch"){B.b0=B.b2=1;B.b1=-2*cw;}
      else if(b.type==="Bandpass"){B.b0=al;B.b1=0;B.b2=-al;}
      else throw new Error("Unsupported filter type: "+b.type);
    }
    return B;
  }
  function magDB(B,f){var w=2*Math.PI*f/FS,c1=Math.cos(w),s1=Math.sin(w),c2=Math.cos(2*w),s2=Math.sin(2*w);
    var nr=B.b0+B.b1*c1+B.b2*c2,ni=-(B.b1*s1+B.b2*s2),dr=B.a0+B.a1*c1+B.a2*c2,di=-(B.a1*s1+B.a2*s2);
    return 10*Math.log10(Math.max(1e-30,(nr*nr+ni*ni)/(dr*dr+di*di)));}
  function bandNodeGain(b){return hasBandGain(b.type)?b.gain:b.type==="Notch"?DBMIN:magDB(coeffs(b),b.freq);}
  function graphFrequencies(){
    // Include exact band centers so narrow notches and resonances are visible.
    var grid=[];for(var i=0;i<=240;i++)grid.push(Math.pow(10,logMin+(logMax-logMin)*i/240));
    var all=bands.concat(showGhost?(otherState().bands||[]):[]);
    all.forEach(function(b){if(b.freq>=FMIN&&b.freq<=FMAX)grid.push(b.freq);});
    freqPts=Array.from(new Set(grid)).sort(function(a,b){return a-b;});
  }
