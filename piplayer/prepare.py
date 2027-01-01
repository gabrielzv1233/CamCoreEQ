#!/usr/bin/env python3
"""Build a static, integrated version of the exact reviewed CamCoreEQ frontend.
Run once against the checked-out source, not on HTTP requests."""
import argparse
import hashlib
import html as escape_html
import json
import re
import shutil
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
BLOB = 'b2ae46931e17afd44c89cfe226fab3f13abc298e'

def git_blob(data):
    return hashlib.sha1(f'blob {len(data)}\0'.encode() + data).hexdigest()

def prepare(source, output):
    raw = source.read_bytes()
    if git_blob(raw) != BLOB:
        raw = raw.replace(b'\r\n', b'\n')
    if git_blob(raw) != BLOB:
        raise SystemExit(f'Unsupported index.html blob: {git_blob(raw)}. Expected {BLOB}. No file changed.')
    lines = raw.decode('utf-8').split('\n')
    edits = []
    def edit(start, end, anchor, text):
        if anchor not in lines[start-1]:
            raise SystemExit(f'Unexpected source at line {start}. No file changed.')
        edits.append((start-1, end, text.rstrip('\n').split('\n') if text else []))
    def snippet(name):
        return (ROOT/'integration'/name).read_text(encoding='utf-8')
    icons = json.loads((ROOT/'integration'/'icons.json').read_text(encoding='utf-8'))
    def icon_button(id, icon, label, classes='sm', disabled=False):
        label = escape_html.escape(label, quote=True)
        return f'<button type="button" id="{id}" class="{classes} eq-icon" title="{label}" aria-label="{label}"'+(' disabled' if disabled else '')+f'><svg viewBox="0 -960 960 960" aria-hidden="true" focusable="false"><path d="{icons[icon]}"/></svg></button>'
    edit(5,5,'<meta name="viewport"','<meta name="viewport" content="width=device-width, initial-scale=1">')
    edit(216,216,"</head>",'<link rel="stylesheet" href="integration.css">\n</head>')
    edit(218,223,'<div class="wrap">','''<div class="wrap">
  <div class="bar eq-header">
    <div class="eq-heading">
      <div class="eq-integrate"><strong id="eqProfile">Loading profile…</strong></div>
      <span id="status" class="pill off"><span class="dot"></span><span id="statusText">Connecting</span></span>
    </div>''')
    edit(224,226,'id="undoBtn"',f'''    <div class="eq-toolbar">
      <div class="eq-history">
        {icon_button('undoBtn','undo','Undo (Ctrl+Z)')}
        {icon_button('redoBtn','redo','Redo (Ctrl+Y)')}
      </div>
      <div class="eq-actions">
        <label title="Apply edits automatically"><input type="checkbox" id="eqLive" aria-label="Live edits" checked disabled>Live</label>
        {icon_button('eqReload','refresh','Reload active DSP profile')}
        {icon_button('eqAutoSave','save','Toggle automatic DSP disk save on release')}
        {icon_button('eqApply','check','Apply EQ to live DSP',disabled=True)}
        {icon_button('saveBtn','save','Save active DSP configuration to disk','sm primary',True)}
      </div>
      <button id="menuBtn" class="sm" title="settings" aria-label="settings">&#9881;</button>
    </div>''')
    edit(228,228,'','')
    edit(229,242,'<div class="bar2">', '\n'.join([
        '  <div class="bar2 eq-presets">',
        '    <select id="presetSel" aria-label="EQ preset" title="Select an EQ preset"><option value="Default">Default</option></select>',
        icon_button('presetSaveBtn','save','Save EQ preset',disabled=True),
        icon_button('presetSaveAsBtn','save_as','Save EQ preset as',disabled=True),
        icon_button('presetRenameBtn','edit_note','Rename EQ preset',disabled=True),
        icon_button('presetDelBtn','delete','Delete EQ preset',disabled=True),
        icon_button('importBtn','upload','Import EQ preset'),
        icon_button('exportBtn','download','Export EQ preset'),
        '  </div>']))
    edit(480,480,'id="bld"','<div id="bld" title="Integration build">CamCoreEQ · v0.9.18</div>')
    edit(316,316,'id="ghostBtn"',icon_button('ghostBtn','motion_blur','Ghost: show the other A/B curve'))
    edit(320,323,'id="legend"', '<div id="legend" class="legend" hidden></div>\n'+snippet('mobile-meter.html')+'\n<span class="spacer"></span>\n'+icon_button('addBtn','add_circle','Add EQ band')+'\n'+icon_button('clearBtn','mop','Clear all EQ bands'))
    edit(327,327,'id="meterBtn"','')
    edit(329,329,'id="mClip"','<div class="mclip" id="mClip" title="Clipping status">–</div>')
    edit(311,312,'id="bypEqBtn"',icon_button('bypEqBtn','pause','Pause EQ (bypass EQ bands)'))
    edit(1306,1306,'function setBypass',lines[1305].replace('updateCompareUI();','updateCompareUI();paintBypassIcon();'))
    edit(302,304,'id="limTxt"','''    <span id="limTxt" hidden>Limiter</span><span id="limSwitch" hidden></span><span id="limAct" hidden></span>
    <span class="spacer"></span><span id="gsafeSwitch" hidden></span>''')
    edit(497,503,'window.EQ_HOST','window.EQ_HOST = location.hostname;\nwindow.EQ_CGI = "api/";\nwindow.EQ_WS = null;')
    edit(600,646,'window.EQ_setHost','window.EQ_setHost = function () {};')
    edit(650,653,'var HOST=','  var HOST=location.hostname;')
    edit(672,672,'function cloneBands','  function cloneBands(a){return a.map(function(b){return {id:b.id||"",type:b.type,freq:b.freq,gain:b.gain,q:b.q,on:b.on!==false};});}')
    edit(681,683,'var bands=','  var bands=[], selected=-1, liveDevices=null, hasLoaded=false, ws=null, wsReady=false;\n  var eqHeadroom=0.3, preampAuto=true, preampManual=-6, limiterOn=false;\n  var bypass="off", slots={A:null,B:null}, active="A", levelMatch=false, showGhost=false;')
    # Remove upstream whole-config generation. Graph, A/B and import/export math remain.
    edit(655,655,'var TYPES=', '  var TYPES=["Peaking","Lowshelf","Highshelf","Highpass","Lowpass","Notch","Bandpass"];')
    edit(709,718,'function coeffs',snippet('filter-math.js'))
    edit(818,818,'if(selected>=0','') # selected filter line duplicates the total; retain the fixed zero grid and optional A/B ghost
    edit(821,821,'var bd=',lines[820].replace('clamp(bd.gain,DBMIN,DBMAX)','clamp(bandNodeGain(bd),DBMIN,DBMAX)'))
    edit(822,822,'node-hit',lines[821].replace('r="16"','r="18"'))
    edit(832,832,'lgEl.innerHTML','    document.getElementById("legend").replaceChildren();')
    edit(896,896,'TYPES.map', '''      ? '<select id="typeSel"'+(byp?" disabled":"")+' title="Filter type">'+TYPES.map(function(t){return '<option value="'+t+'" '+(t===b.type?"selected":"")+'>'+bandLabel(t)+'</option>';}).join("")+'</select>' ''')
    edit(900,900,'id="gInp"',lines[899].replace('"+(has?b.gain', '"+(has?b.gain') .replace('(has?b.gain.toFixed(1):"")','(has&&hasBandGain(b.type)?b.gain.toFixed(1):"")').replace("+dis+' title=\"gain", "+(has&&!hasBandGain(b.type)?' disabled':dis)+' title=\"gain"))
    edit(905,905,'typeSel',lines[904].replace('b.type=this.value;','var previous=b.type;b.type=this.value;if(!hasBandGain(b.type))b.gain=0;if(hasBandGain(previous)&&!hasBandGain(b.type))b.q=0.707;'))
    edit(911,911,'gInp.oninput',lines[910].replace('if(!isNaN(v))','if(hasBandGain(b.type)&&!isNaN(v))'))
    edit(914,914,'gInp.onchange',lines[913].replace('this.value=b.gain.toFixed(1);','if(!hasBandGain(b.type))return;this.value=b.gain.toFixed(1);'))
    edit(1128,1128,'b.gain=clamp',lines[1127].replace('b.gain=clamp','if(hasBandGain(b.type))b.gain=clamp'))
    edit(1328,1329,'e.key==="ArrowUp"', '\n'.join(lines[1327:1329]).replace('else if(e.key==="ArrowUp")','else if(e.key==="ArrowUp"&&hasBandGain(b.type))').replace('else if(e.key==="ArrowDown")','else if(e.key==="ArrowDown"&&hasBandGain(b.type))'))
    edit(1137,1137,'var tn=', '    var tn=bandLabel(b.type);')
    edit(1142,1142,'Gain', '''      +'<div class="bt-kv"><span>Gain</span><b>'+(hasBandGain(b.type)?((b.gain>=0?"+":"")+(+b.gain).toFixed(1)+" dB"):"N/A")+'</b></div>' ''')
    edit(1453,1458,'function peqType',snippet('filter-import.js'))
    edit(1469,1469,'out.push',lines[1468].replace('gain:clamp(gm?parseFloat(gm[1]):0,-GAIN_LIMIT,GAIN_LIMIT)','gain:hasBandGain(type)?clamp(gm?parseFloat(gm[1]):0,-GAIN_LIMIT,GAIN_LIMIT):0'))
    edit(1496,1496,'return null;', '''    if(["highpass","hp","hpq"].indexOf(t)>=0)return "Highpass";
    if(["lowpass","lp","lpq"].indexOf(t)>=0)return "Lowpass";
    if(["notch","no"].indexOf(t)>=0)return "Notch";
    if(["bandpass","bp"].indexOf(t)>=0)return "Bandpass";
    return null;}''')
    edit(1521,1522,'gnRaw==null', '''    if(hasBandGain(ty)&&gnRaw==null){rep.skip.push("1 malformed filter: missing gain");return {skip:1};}
    var gn=hasBandGain(ty)?numOf(gnRaw):0;if(!isFinite(gn)){rep.skip.push("1 malformed filter: invalid gain");return {skip:1};}''')
    edit(1649,1650,'function expTypeTok',snippet('filter-export.js'))
    edit(1659,1659,'out.push',lines[1658].replace('+" Hz Gain "+(+b.gain).toFixed(1)+" dB Q "','+" Hz"+(hasBandGain(b.type)?" Gain "+(+b.gain).toFixed(1)+" dB":"")+" Q "'))
    edit(848,848,'document.getElementById("clipMsg")',lines[847]+'\n    document.querySelector(".cliprow").hidden=!clip;')
    edit(362,362,'class="sel cliprow"','<div class="sel cliprow" hidden><span id="clipMsg"></span></div>')
    edit(894,894,'el.classList.toggle',lines[893]+'\n    el.classList.toggle("empty-band",!has);')
    edit(898,898,'el.innerHTML=', '''    el.innerHTML=(has?'':'<span class="selband"><span class="s2">No bands</span></span>')+sel+''')
    edit(903,903,'id="onSel"',"""      '<span class="selbtns"><button type="button" id="onSel" class="sm eq-icon '+(has&&b.on!==false?'band-on':'band-off')+'"'+dis+' title="'+(has&&b.on===false?'Enable band':'Disable band')+'" aria-label="'+(has&&b.on===false?'Enable band':'Disable band')+'" aria-pressed="'+String(has&&b.on!==false)+'"><svg viewBox="0 -960 960 960" aria-hidden="true"><path d="POWER"/></svg></button><button type="button" id="delSel" class="sm eq-icon"'+dis+' title="Delete band" aria-label="Delete band"><svg viewBox="0 -960 960 960" aria-hidden="true"><path d="TRASH"/></svg></button></span>';""".replace('POWER',icons['mode_off_on']).replace('TRASH',icons['delete']))
    edit(775,785,'function sizeMeter',snippet('layout.js'))
    edit(787,792,'function placeCluster','  function placeCluster(){}')
    edit(794,794,"function renderGraph",'  function renderGraph(){layoutMeter();VW=Math.max(230,host.clientWidth||900);VH=VW<600?300:Math.min(430,Math.round(VW*0.48));pW=VW-mL-mR;pH=VH-mT-mB;graphFrequencies();')
    edit(811,811,"if(LBLF[f])",lines[810].replace("if(LBLF[f])", "if(LBLF[f]&&(VW>=600||[20,100,1000,10000].indexOf(f)>=0))"))
    edit(1090,1093,'function addBand',snippet('bands.js'))
    edit(1120,1120,'addBand(xInv',lines[1119].replace('addBand(xInv(l0.x),yInv(l0.y),"Peaking")','addBand(xInv(l0.x),0,"Peaking")'))
    edit(1126,1126,'else if(selected', '    } });')
    edit(1307,1307,'function switchSlot',lines[1306].replace('selected=-1;',''))
    edit(1361,1361,'getElementById("addBtn")',lines[1360].replace('addBand(1000,3,','addBand(1000,0,'))
    edit(1636,1636,'if(res.bands.length)',lines[1635].replace('window.__preset="imported";',''))
    edit(1640,1640,'selected=-1','    selected=nextSelection(selected,bands.length);')
    edit(1125,1125,"document.addEventListener",lines[1124].replace('document.addEventListener("pointerup",onUp);','document.addEventListener("pointerup",onUp);document.addEventListener("pointercancel",onUp);'))
    edit(1129,1129,"function onUp",lines[1128].replace('document.removeEventListener("pointerup",onUp);','document.removeEventListener("pointerup",onUp);document.removeEventListener("pointercancel",onUp);').replace('drag.i=-1;','drag.i=-1;scheduleLive();'))
    edit(922,987,'var TEMPLATE_DEV','')
    edit(1031,1037,'var lastSend=',snippet('editor.js'))
    edit(1039,1039,'function setDirty','  function setDirty(d){if(base)paintIntegration();}')
    edit(1051,1055,'function saveLog','''  function saveLog(){try{localStorage.setItem("camcoreeqLog",JSON.stringify(msgs.slice(-MSG_MAX)));}catch(e){}}
  function loadLog(){try{var arr=JSON.parse(localStorage.getItem("camcoreeqLog")||"[]");if(Array.isArray(arr))msgs=arr.filter(function(m){return m&&typeof m.text==="string"&&typeof m.ts==="string";}).slice(-MSG_MAX);}catch(e){}renderMsgs();}''')
    # Do not allow logs from storage to create injected markup through the old renderer.
    edit(1061,1061,'list.innerHTML=msgs.map','''    list.innerHTML=msgs.map(function(m){var sev=Object.prototype.hasOwnProperty.call(SEVLBL,m.sev)?m.sev:"info";return '<div class="msgrow sev-'+sev+'"><span class="mts">'+bqEsc(String(m.ts).slice(-8))+'</span><span class="msev">'+SEVLBL[sev]+'</span><span class="mcat">'+bqEsc(String(m.cat||""))+'</span><span class="mtxt" title="'+bqEsc(String(m.text)).replace(/"/g,"&quot;")+'">'+bqEsc(String(m.text))+'</span></div>';}).join("");''')
    edit(1086,1088,'function save(withLoud)','')
    edit(1102,1103,'function saveState','  function saveState(){}')
    edit(1109,1109,'paintPa();',lines[1108].replace('selected=-1','selected=nextSelection(selected,bands.length)'))
    edit(1106,1107,'function loadState','''  function loadState(o){bands=(o.bands||[]).map(function(b){return {id:b.id||"",type:b.type,freq:+b.freq,gain:+(b.gain||0),q:+b.q,on:b.on!==false};});biquadStacks=cloneStacks(o.biquadStacks);
    eqHeadroom=o.headroom==null?0.3:clamp(+o.headroom,-5,5);preampAuto=o.preampAuto!==false;preampManual=(o.preampManual==null?-12:+o.preampManual);limiterOn=false;''')
    edit(1347,1359,'function connect','')
    edit(1368,1391,'var CMD_URL','  function tcmd(c){}')
    edit(1403,1451,'function refreshPresets',snippet('presets.js'))
    edit(1908,1908,'loadSettings();','''  guardOn=false;safeStartOn=false;loadUI();syncLoudUI();syncXfUI();slots.A=stateObj();slots.B=stateObj();updateCompareUI();commit();render();connect();loadLog();applyMsgMode();sizeMeter();window.addEventListener("resize",renderGraph);setTimeout(renderGraph,120);''')
    edit(1911,2188,'live status panels',snippet('telemetry.js'))
    edit(295,300,'id="preampRow"','''<div class="bar2" id="preampRow"><div class="grp eq-preamp"><label class="eq-pa-option eq-preamp-gain"><span>Preamp</span><input type="number" id="preampInp" class="ninp" step="0.1" min="-40" max="0" value="-6" aria-label="Preamp gain"><span>dB</span></label><div class="eq-pa-option"><span>Auto</span>
    <span id="paSwitch" class="paswitch" role="switch" tabindex="0" aria-label="Automatic preamp" aria-checked="false"><span id="paKnob" class="paknob"></span></span></div><label class="eq-pa-option eq-head"><span>Head</span> <input id="eqHead" class="ninp" type="number" min="-5" max="5" step="0.1" value="0.3" aria-label="Automatic headroom"><span>dB</span></label></div>''')
    edit(301,301,'<span class="sep" style="margin:0 8px"></span>','')
    edit(750,750,"function srcA",lines[749].replace("preampAuto:preampAuto","headroom:eqHeadroom,preampAuto:preampAuto"))
    edit(757,757,'function preampOf','''  function preampOf(src,eff){if(src.preampAuto){var pk=peakCombined(eff,src.biquadStacks||[])+xfPeakBump();return Math.max(-60,Math.floor(Math.min(0,-(src.headroom==null?0.3:src.headroom)-pk)*1000)/1000);}return src.preampManual;}''')
    edit(849,853,'var inp=','''    var inp=document.getElementById("preampInp"),head=document.getElementById("eqHead");
    inp.disabled=preampAuto; if((document.activeElement!==inp&&!document.body.classList.contains("scrubbing"))||preampAuto)inp.value=+pa.toFixed(3);
    head.disabled=!preampAuto;if(document.activeElement!==head&&!document.body.classList.contains("scrubbing"))head.value=eqHeadroom;''')
    edit(1096,1096,'function stateObj',lines[1095].replace('preampAuto:preampAuto','headroom:eqHeadroom,preampAuto:preampAuto'))
    edit(1169,1169,'makeScrub',lines[1168]+'''\n  makeScrub(document.getElementById("eqHead"));
  document.getElementById("eqHead").oninput=function(){var v=parseFloat(this.value);if(isFinite(v)){eqHeadroom=clamp(v,-5,5);renderGraph();renderHeadroom();apply();}};
  document.getElementById("eqHead").onchange=function(){var v=parseFloat(this.value);eqHeadroom=isFinite(v)?clamp(v,-5,5):0.3;this.value=eqHeadroom;commit();render();apply();};''')
    edit(861,890,'function makeScrub',snippet('scrub.js'))
    edit(1059,1059,'if(!msgs.length)', '')
    edit(1062,1062,'if(msgCollapsed', '    for(var i=msgs.length;i<5;i++){var blank=document.createElement("div");blank.className="msgrow eq-log-empty";blank.setAttribute("aria-hidden","true");list.appendChild(blank);}\n'+lines[1061])
    edit(1165,1165,'preampInp', '  document.getElementById("preampInp").oninput=function(){var v=parseFloat(this.value);if(!isNaN(v)){preampManual=clamp(v,-40,0);renderGraph();renderHeadroom();apply();setDirty(true);}};')
    edit(307,307,'class="panel"','  <div class="panel eq-graph-panel">')
    # Non-overlapping source edits only; apply from bottom up.
    for a,b,text in sorted(edits,reverse=True):
        lines[a:b]=text
    html='\n'.join(lines)
    for bad in ('new WebSocket(', 'SetConfigJson:', 'TEMPLATE_DEV', '/cgi-bin/', 'http://" + window.EQ_HOST'):
        if bad in html:
            raise SystemExit(f'Unexpected legacy network/config marker: {bad}. No file changed.')
    if shutil.which("node"):
        for script in re.findall(r"<script(?:\s[^>]*)?>(.*?)</script>", html, re.S|re.I):
            with tempfile.TemporaryDirectory() as tmp:
                js=Path(tmp)/"check.js";js.write_text(script,encoding="utf-8")
                subprocess.run(["node","--check",str(js)],check=True)
    output.parent.mkdir(parents=True,exist_ok=True)
    output.write_text(html,encoding='utf-8',newline='\n')
    print(f'Prepared {output} from reviewed blob {BLOB}')

if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('source',nargs='?',type=Path,default=ROOT.parent/'index.html',help='path to pinned upstream index.html (defaults to ../index.html)')
    p.add_argument('--output',type=Path,default=ROOT/'web'/'index.html')
    a=p.parse_args()
    prepare(a.source,a.output)
