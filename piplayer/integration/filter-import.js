  function peqType(s){s=(s||"").toUpperCase();
    if(/\bHSC?\b/.test(s)||/HIGH[\s_-]?SHELF/.test(s))return "Highshelf";
    if(/\bLSC?\b/.test(s)||/LOW[\s_-]?SHELF/.test(s))return "Lowshelf";
    if(/\bHPQ?\b|\bHIGH[\s_-]?PASS\b/.test(s))return "Highpass";
    if(/\bLPQ?\b|\bLOW[\s_-]?PASS\b/.test(s))return "Lowpass";
    if(/\bNOTCH\b|\b(?:ON|OFF)\s+NO\b/.test(s))return "Notch";
    if(/\bBP\b|\bBAND[\s_-]?PASS\b/.test(s))return "Bandpass";
    if(/\bP(?:K|EQ|EAK(?:ING)?)\b/.test(s)||/\bBELL\b/.test(s))return "Peaking";
    return null;}
  function unsupType(s){return /\b(AP|ALL[\s_-]?PASS|LR\d*|BUTTERWORTH|NONE)\b/i.test(s);}
