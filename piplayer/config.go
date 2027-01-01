package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

type obj = map[string]any
type Band struct {
	ID   string  `json:"id,omitempty"`
	Type string  `json:"type"`
	Freq float64 `json:"freq"`
	Gain float64 `json:"gain"`
	Q    float64 `json:"q"`
	On   bool    `json:"on"`
}
type Intent struct {
	Preset       *string `json:"preset,omitempty"`
	DiskRevision string  `json:"diskRevision"`
	Revision     string  `json:"revision"`
	Profile      string  `json:"profile"`
	Bands        []Band  `json:"bands"`
	Preamp       float64 `json:"preamp"`
}

func (in *Intent) UnmarshalJSON(raw []byte) error {
	type alias Intent
	var a alias
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&a); e != nil {
		return e
	}
	var m map[string]json.RawMessage
	if e := json.Unmarshal(raw, &m); e != nil {
		return e
	}
	for _, k := range []string{"revision", "profile", "diskRevision", "preamp", "bands"} {
		if v := m[k]; len(v) == 0 || string(v) == "null" {
			return fmt.Errorf("missing %s", k)
		}
	}
	var bands []map[string]json.RawMessage
	if e := json.Unmarshal(m["bands"], &bands); e != nil {
		return e
	}
	for i, b := range bands {
		for _, k := range []string{"type", "freq", "gain", "q", "on"} {
			if v := b[k]; len(v) == 0 || string(v) == "null" {
				return fmt.Errorf("band %d missing %s", i+1, k)
			}
		}
	}
	*in = Intent(a)
	return nil
}

type View struct {
	ActivePreset string  `json:"activePreset"`
	DiskRevision string  `json:"diskRevision"`
	Revision     string  `json:"revision"`
	Profile      string  `json:"profile"`
	SampleRate   float64 `json:"sampleRate"`
	Bands        []Band  `json:"bands"`
	Preamp       float64 `json:"preamp"`
	Editable     bool    `json:"editable"`
	Reason       string  `json:"reason,omitempty"`
	Dirty        *bool   `json:"dirty"`
	Preview      bool    `json:"preview"`
	State        any     `json:"state,omitempty"`
}
type layout struct {
	first, last, pre int
	names            map[string]bool
}

var legacy = regexp.MustCompile(`^EQ_[0-9]+Hz$`)
var managed = regexp.MustCompile(`^camcoreeq_[0-9]+$`)

func owned(s string) bool {
	return s == "Bass" || s == "Treble" || legacy.MatchString(s) || managed.MatchString(s)
}
func asObj(x any) obj    { v, _ := x.(map[string]any); return v }
func asList(x any) []any { v, _ := x.([]any); return v }
func str(x any) string   { v, _ := x.(string); return v }
func num(x any) float64 {
	v, ok := x.(float64)
	if !ok {
		return math.NaN()
	}
	return v
}
func boolFlag(x any) bool                { v, _ := x.(bool); return v }
func finite(n float64) bool              { return !math.IsNaN(n) && !math.IsInf(n, 0) }
func digest(b []byte) string             { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func canonical(c obj) []byte             { b, _ := json.Marshal(c); return b }
func revision(c obj, path string) string { return digest(append([]byte(path+"\x00"), canonical(c)...)) }
func stereo(s obj) bool {
	a := asList(s["channels"])
	return len(a) == 2 && num(a[0]) == 0 && num(a[1]) == 1
}
func hasGain(t string) bool { return t == "Peaking" || t == "Lowshelf" || t == "Highshelf" }
func supported(t string) bool {
	return hasGain(t) || t == "Highpass" || t == "Lowpass" || t == "Notch" || t == "Bandpass"
}
func validateBand(b Band, sr float64) error {
	if !supported(b.Type) || (!hasGain(b.Type) && b.Gain != 0) || !finite(b.Freq) || !finite(b.Gain) || !finite(b.Q) || b.Freq < 10 || b.Freq >= sr/2 || b.Gain < -24 || b.Gain > 24 || b.Q < 0.1 || b.Q > 20 {
		return fmt.Errorf("invalid band: %s / %g Hz / %g dB / Q %g", b.Type, b.Freq, b.Gain, b.Q)
	}
	return nil
}
func inspect(c obj, path string) (View, layout) {
	v := View{Revision: revision(c, path), Profile: path, Bands: []Band{}, SampleRate: num(asObj(c["devices"])["samplerate"])}
	l := layout{-1, -1, -1, map[string]bool{}}
	bad := func(s string) (View, layout) { v.Reason = s; return v, l }
	d := asObj(c["devices"])
	if !finite(v.SampleRate) || v.SampleRate < 1000 || num(asObj(d["capture"])["channels"]) != 2 || num(asObj(d["playback"])["channels"]) != 2 {
		if !finite(v.SampleRate) {
			v.SampleRate = 0
		}
		return bad("Only stereo capture and playback profiles are supported")
	}
	fs := asObj(c["filters"])
	pipe := asList(c["pipeline"])
	if fs == nil || pipe == nil {
		return bad("No explicit filter pipeline")
	}
	// Refuse mixers/processors before or in the EQ region: channel identity is ambiguous.
	counts := map[string]int{}
	for _, raw := range pipe {
		for _, n := range asList(asObj(raw)["names"]) {
			counts[str(n)]++
		}
	}
	for i, raw := range pipe {
		s := asObj(raw)
		ns := asList(s["names"])
		if str(s["type"]) != "Filter" {
			continue
		}
		if len(ns) == 1 && str(ns[0]) == "preamp" {
			f := asObj(fs["preamp"])
			p := asObj(f["parameters"])
			g := num(p["gain"])
			if l.pre >= 0 || !stereo(s) || boolFlag(s["bypassed"]) || counts["preamp"] != 1 || str(f["type"]) != "Gain" || boolFlag(p["mute"]) || boolFlag(p["inverted"]) || (str(p["scale"]) != "" && str(p["scale"]) != "dB") || !finite(g) || g < -60 || g > 12 {
				return bad("Preamp is not a dedicated unmuted stereo gain stage")
			}
			l.pre = i
			v.Preamp = g
			continue
		}
		anyOwned := false
		for _, n := range ns {
			anyOwned = anyOwned || owned(str(n))
		}
		if !anyOwned {
			continue
		}
		if !stereo(s) || l.last >= 0 && i != l.last+1 {
			return bad("EQ stages are not one contiguous stereo region")
		}
		if l.first < 0 {
			l.first = i
		}
		l.last = i
		for k, x := range s {
			if k != "type" && k != "channels" && k != "names" && k != "bypassed" && x != nil {
				return bad("EQ stage contains extra metadata; review in Advanced DSP")
			}
		}
		for _, n := range ns {
			name := str(n)
			f := asObj(fs[name])
			p := asObj(f["parameters"])
			if !owned(name) || counts[name] != 1 || str(f["type"]) != "Biquad" {
				return bad("EQ stage contains a shared or unmanaged filter: " + name)
			}
			for k, x := range f {
				if k != "type" && k != "parameters" && x != nil {
					return bad("EQ filter has extra metadata: " + name)
				}
			}
			for k, x := range p {
				if k != "type" && k != "freq" && k != "gain" && k != "q" && x != nil {
					return bad("EQ filter uses unsupported parameters: " + name)
				}
			}
			typ := str(p["type"])
			gain := num(p["gain"])
			if supported(typ) && !hasGain(typ) {
				if p["gain"] != nil {
					return bad("Gainless EQ filter contains gain parameter: " + name)
				}
				gain = 0
			}
			b := Band{name, typ, num(p["freq"]), gain, num(p["q"]), !boolFlag(s["bypassed"])}
			if e := validateBand(b, v.SampleRate); e != nil {
				return bad(e.Error())
			}
			v.Bands = append(v.Bands, b)
			l.names[name] = true
		}
	}
	if l.pre < 0 {
		return bad("No dedicated preamp stage; initialize the profile in Advanced DSP first")
	}
	if l.first < 0 {
		return bad("No recognized EQ region; initialize a Bass, Treble or EQ_<Hz>Hz filter in Advanced DSP first")
	}
	if l.pre >= l.first {
		return bad("Preamp must precede the EQ region")
	}
	for i := 0; i <= l.last; i++ {
		if str(asObj(pipe[i])["type"]) != "Filter" {
			return bad("Mixer or processor before EQ; channel routing requires manual review")
		}
	}
	v.Editable = true
	return v, l
}
func merge(c obj, path string, in Intent) (obj, error) {
	v, l := inspect(c, path)
	if !v.Editable {
		return nil, errors.New(v.Reason)
	}
	if in.Revision != v.Revision || in.Profile != path {
		return nil, errConflict
	}
	if !finite(in.Preamp) || in.Preamp < -60 || in.Preamp > 12 {
		return nil, errors.New("preamp must be -60 to +12 dB")
	}
	if len(in.Bands) < 1 || len(in.Bands) > 64 {
		return nil, errors.New("keep 1 to 64 bands; use a disabled zero-gain band for a flat curve")
	}
	var next obj
	if e := json.Unmarshal(canonical(c), &next); e != nil {
		return nil, e
	}
	fs := asObj(next["filters"])
	pipe := asList(next["pipeline"])
	for n := range l.names {
		delete(fs, n)
	}
	asObj(asObj(fs["preamp"])["parameters"])["gain"] = in.Preamp
	var stages []any
	used := map[string]bool{}
	j := 0
	for _, b := range in.Bands {
		if e := validateBand(b, v.SampleRate); e != nil {
			return nil, e
		}
		name := b.ID
		if name != "" && !l.names[name] {
			return nil, errors.New("unknown band identity")
		}
		if name == "" {
			for {
				j++
				name = fmt.Sprintf("camcoreeq_%d", j)
				if !l.names[name] && fs[name] == nil && !used[name] {
					break
				}
			}
		}
		if used[name] || fs[name] != nil {
			return nil, errors.New("duplicate band identity")
		}
		used[name] = true
		params := obj{"type": b.Type, "freq": b.Freq, "q": b.Q}
		if hasGain(b.Type) {
			params["gain"] = b.Gain
		}
		fs[name] = obj{"type": "Biquad", "parameters": params}
		if len(stages) > 0 && boolFlag(asObj(stages[len(stages)-1])["bypassed"]) == !b.On {
			s := asObj(stages[len(stages)-1])
			s["names"] = append(asList(s["names"]), name)
		} else {
			stages = append(stages, obj{"type": "Filter", "channels": []any{float64(0), float64(1)}, "names": []any{name}, "bypassed": !b.On})
		}
	}
	out := append([]any{}, pipe[:l.first]...)
	out = append(out, stages...)
	out = append(out, pipe[l.last+1:]...)
	next["pipeline"] = out
	return next, nil
}
func prettyPath(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
