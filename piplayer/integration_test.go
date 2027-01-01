package main

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func intent(v View) Intent {
	return Intent{DiskRevision: v.DiskRevision, Revision: v.Revision, Profile: v.Profile, Bands: append([]Band{}, v.Bands...), Preamp: v.Preamp}
}
func TestMergePreservesRouting(t *testing.T) {
	m := mockEngine()
	old := canonical(m.cfg)
	v, _ := inspect(m.cfg, m.path)
	if !v.Editable || len(v.Bands) != 12 {
		t.Fatal(v)
	}
	in := intent(v)
	in.Bands[0].Gain = 3
	in.Bands[1].On = false
	in.Bands = append(in.Bands, Band{Type: "Peaking", Freq: 2500, Gain: -3, Q: 2, On: true})
	in.Preamp = -8
	next, e := merge(m.cfg, m.path, in)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(old, canonical(m.cfg)) {
		t.Fatal("original mutated")
	}
	for _, k := range []string{"devices", "mixers", "processors"} {
		if !reflect.DeepEqual(m.cfg[k], next[k]) {
			t.Fatal(k)
		}
	}
	if !reflect.DeepEqual(asObj(m.cfg["filters"])["Highpass"], asObj(next["filters"])["Highpass"]) {
		t.Fatal("HPF changed")
	}
	if !reflect.DeepEqual(asList(m.cfg["pipeline"])[:2], asList(next["pipeline"])[:2]) {
		t.Fatal("unmanaged pipeline changed")
	}
	out, _ := inspect(next, m.path)
	if !out.Editable || len(out.Bands) != 13 || out.Bands[1].On || out.Preamp != -8 || out.Bands[0].ID != "Bass" || out.Bands[12].ID == "" {
		t.Fatal(out)
	}
}
func TestRefuseUnsafeLayouts(t *testing.T) {
	cases := map[string]func(obj){"shared": func(c obj) { p := asObj(asList(c["pipeline"])[1]); p["names"] = append(asList(p["names"]), "Bass") }, "mixed": func(c obj) { p := asObj(asList(c["pipeline"])[2]); p["names"] = append(asList(p["names"]), "Highpass") }, "mono": func(c obj) { asObj(asList(c["pipeline"])[2])["channels"] = []any{float64(0)} }, "linear": func(c obj) { asObj(asObj(asObj(c["filters"])["preamp"])["parameters"])["scale"] = "linear" }, "mixer": func(c obj) {
		c["pipeline"] = append([]any{obj{"type": "Mixer", "name": "x"}}, asList(c["pipeline"])...)
	}, "metadata": func(c obj) { asObj(asList(c["pipeline"])[2])["description"] = "must preserve" }, "unsupported": func(c obj) { asObj(asObj(asObj(c["filters"])["Bass"])["parameters"])["type"] = "Allpass" }}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			m := mockEngine()
			fn(m.cfg)
			v, _ := inspect(m.cfg, m.path)
			if v.Editable || v.Reason == "" {
				t.Fatal(v)
			}
		})
	}
}
func TestRejectInvalidIntent(t *testing.T) {
	m := mockEngine()
	v, _ := inspect(m.cfg, m.path)
	for name, fn := range map[string]func(*Intent){"stale": func(i *Intent) { i.Revision = "stale" }, "profile": func(i *Intent) { i.Profile = "other" }, "nyquist": func(i *Intent) { i.Bands[0].Freq = 22050 }, "Q": func(i *Intent) { i.Bands[0].Q = 0 }, "gain": func(i *Intent) { i.Bands[0].Gain = 100 }, "identity": func(i *Intent) { i.Bands[0].ID = "Highpass" }, "duplicate": func(i *Intent) { i.Bands[1].ID = i.Bands[0].ID }, "preamp": func(i *Intent) { i.Preamp = 100 }, "clear": func(i *Intent) { i.Bands = nil }} {
		t.Run(name, func(t *testing.T) {
			in := intent(v)
			fn(&in)
			if _, e := merge(m.cfg, m.path, in); e == nil {
				t.Fatal("accepted invalid intent")
			}
		})
	}
}
func req(t *testing.T, f http.HandlerFunc, method, path string, body any, header bool) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	if header {
		r.Header.Set("X-Camilla-EQ", "1")
	}
	w := httptest.NewRecorder()
	f(w, r)
	return w
}
func getView(t *testing.T, a *app) View {
	w := req(t, a.config, "GET", "/api/config", nil, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var v View
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestMockHTTP(t *testing.T) {
	m := mockEngine()
	a := &app{engine: m, preview: true, data: t.TempDir()}
	before := canonical(m.cfg)
	v := getView(t, a)
	if !v.Preview || !v.Editable || v.Dirty == nil || *v.Dirty {
		t.Fatal(v)
	}
	if !bytes.Equal(before, canonical(m.cfg)) {
		t.Fatal("GET wrote config")
	}
	in := intent(v)
	in.Bands[2].Gain = -4
	if w := req(t, a.mutate, "POST", "/api/apply", in, false); w.Code != 403 {
		t.Fatal(w.Code)
	}
	w := req(t, a.mutate, "POST", "/api/apply", in, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var applied View
	json.Unmarshal(w.Body.Bytes(), &applied)
	if !*applied.Dirty || applied.Revision == v.Revision {
		t.Fatal(applied)
	}
	a.lastWrite = time.Time{}
	w = req(t, a.mutate, "POST", "/api/apply", in, true)
	if w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	a.lastWrite = time.Time{}
	bad := intent(applied)
	bad.DiskRevision = "bad"
	if w = req(t, a.mutate, "POST", "/api/save", bad, true); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	a.lastWrite = time.Time{}
	w = req(t, a.mutate, "POST", "/api/save", intent(applied), true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	v = getView(t, a)
	if *v.Dirty {
		t.Fatal("save failed")
	}
	m.path = "preview/changed.yml"
	a.lastWrite = time.Time{}
	if w = req(t, a.mutate, "POST", "/api/apply", intent(v), true); w.Code != 409 {
		t.Fatal(w.Code)
	}
}
func TestWriteLockAndPresets(t *testing.T) {
	a := &app{engine: mockEngine(), readOnly: true, data: t.TempDir()}
	v := getView(t, a)
	if v.Editable {
		t.Fatal("locked profile editable")
	}
	if w := req(t, a.mutate, "POST", "/api/apply", intent(v), true); w.Code != 403 {
		t.Fatal(w.Code)
	}
	p := obj{"bands": []any{obj{"type": "Peaking", "freq": 1000, "gain": -2, "q": 1, "on": true}}}
	for _, name := range []string{"Default", "default", "DEFAULT"} {
		for _, method := range []string{"POST", "DELETE", "GET"} {
			if w := req(t, a.presets, method, "/api/presets?name="+name, p, true); w.Code != 403 {
				t.Fatal("factory preset not protected", method, name, w.Code)
			}
		}
	}
	if w := req(t, a.presets, "POST", "/api/presets?name=../x", p, true); w.Code == 200 {
		t.Fatal("traversal accepted")
	}
	if w := req(t, a.presets, "POST", "/api/presets?name=%3Cscript%3E", p, true); w.Code == 200 {
		t.Fatal("markup accepted")
	}
	if w := req(t, a.presets, "POST", "/api/presets?name=Car", p, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := req(t, a.presets, "GET", "/api/presets", nil, false); w.Body.String() != "[\"Car\"]\n" {
		t.Fatal(w.Body.String())
	}
	if w := req(t, a.presets, "DELETE", "/api/presets?name=Car", nil, true); w.Code != 200 {
		t.Fatal(w.Code)
	}
}
func TestProfilePathChecks(t *testing.T) {
	root := t.TempDir()
	l := live{root: root}
	p := filepath.Join(root, "a.yml")
	os.WriteFile(p, []byte("x"), 0600)
	if _, b, _, e := l.file(p); e != nil || string(b) != "x" {
		t.Fatal(e)
	}
	outside := filepath.Join(t.TempDir(), "outside.yml")
	os.WriteFile(outside, []byte("secret"), 0600)
	if _, _, _, e := l.file(outside); e == nil {
		t.Fatal("outside path accepted")
	}
	if e := os.Symlink(outside, filepath.Join(root, "link.yml")); e == nil {
		if _, _, _, e := l.file(filepath.Join(root, "link.yml")); e == nil {
			t.Fatal("symlink accepted")
		}
	}
}

// Emulate the documented CamillaDSP 4.1.3 wire protocol without any audio hardware.
type fakeDSP struct {
	mu              sync.Mutex
	cfg             obj
	path            string
	reject          bool
	writes          int
	changeBeforeSet bool
}

func (f *fakeDSP) server(t *testing.T) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, rw, e := w.(http.Hijacker).Hijack()
		if e != nil {
			return
		}
		defer c.Close()
		h := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(h[:]))
		rw.Flush()
		for {
			b, e := readClient(rw.Reader)
			if e != nil {
				return
			}
			var command string
			var arg string
			if json.Unmarshal(b, &command) != nil {
				var x map[string]string
				if json.Unmarshal(b, &x) != nil {
					return
				}
				for k, v := range x {
					command, arg = k, v
				}
			}
			f.mu.Lock()
			result := obj{"result": "Ok"}
			switch command {
			case "GetConfigFilePath":
				result["value"] = f.path
			case "GetState":
				result["value"] = "Running"
			case "GetConfigJson", "GetConfig":
				result["value"] = string(canonical(f.cfg))
			case "ReadConfig", "ValidateConfig":
				result["value"] = arg
			case "ValidateConfigJson":
				if f.reject {
					result["result"] = obj{"ConfigValidationError": "test reject"}
				} else {
					result["value"] = arg
				}
				if f.changeBeforeSet {
					f.path = "/different.yml"
				}
			case "SetConfigJson":
				var next obj
				json.Unmarshal([]byte(arg), &next)
				f.cfg = next
				f.writes++
			default:
				result["result"] = "InvalidRequestError"
			}
			f.mu.Unlock()
			resp, _ := json.Marshal(obj{command: result})
			if e = sendServer(c, resp); e != nil {
				return
			}
		}
	}))
	t.Cleanup(s.Close)
	return strings.TrimPrefix(s.URL, "http://")
}
func readClient(r *bufio.Reader) ([]byte, error) {
	var h [2]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return nil, e
	}
	if h[0]&15 != 1 || h[1]&128 == 0 {
		return nil, errors.New("unexpected frame")
	}
	n := uint64(h[1] & 127)
	if n == 126 {
		var z uint16
		if e := binary.Read(r, binary.BigEndian, &z); e != nil {
			return nil, e
		}
		n = uint64(z)
	} else if n == 127 {
		if e := binary.Read(r, binary.BigEndian, &n); e != nil {
			return nil, e
		}
	}
	if n > maxFrame {
		return nil, errors.New("too large")
	}
	var k [4]byte
	if _, e := io.ReadFull(r, k[:]); e != nil {
		return nil, e
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		return nil, e
	}
	for i := range b {
		b[i] ^= k[i%4]
	}
	return b, nil
}
func sendServer(c net.Conn, b []byte) error {
	var h bytes.Buffer
	h.WriteByte(0x81)
	if len(b) < 126 {
		h.WriteByte(byte(len(b)))
	} else {
		h.WriteByte(126)
		binary.Write(&h, binary.BigEndian, uint16(len(b)))
	}
	h.Write(b)
	_, e := io.Copy(c, &h)
	return e
}
func TestLiveProtocolApplyAndSave(t *testing.T) {
	m := mockEngine()
	root := t.TempDir()
	p := filepath.Join(root, "default.yml")
	if err := os.WriteFile(p, canonical(m.cfg), 0640); err != nil {
		t.Fatal(err)
	}
	origInfo, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeDSP{cfg: m.cfg, path: p}
	l := live{root: root, addr: f.server(t)}
	old, e := l.snapshot()
	if e != nil {
		t.Fatal(e)
	}
	v, _ := inspect(old.cfg, old.path)
	in := intent(v)
	in.Bands[0].Gain = -3
	next, e := merge(old.cfg, old.path, in)
	if e != nil {
		t.Fatal(e)
	}
	applied, e := l.apply(old, next)
	if e != nil {
		t.Fatal(e)
	}
	if !same(applied, snapshot{cfg: next, path: p}) {
		t.Fatal("readback mismatch")
	}
	b, _ := os.ReadFile(p)
	if !bytes.Equal(b, canonical(m.cfg)) {
		t.Fatal("apply changed disk")
	}
	saved, e := l.save(applied)
	if e != nil {
		t.Fatal(e)
	}
	if saved.disk != digest(canonical(next)) {
		t.Fatal("save hash")
	}
	b, _ = os.ReadFile(p)
	if !bytes.Equal(b, canonical(next)) {
		t.Fatal("file mismatch")
	}
	backups, _ := filepath.Glob(p + ".camcoreeq-*.bak")
	if len(backups) != 1 {
		t.Fatal("backup missing")
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != origInfo.Mode().Perm() {
		t.Fatalf("mode changed across save: before=%04o after=%04o", origInfo.Mode().Perm(), info.Mode().Perm())
	}
	if runtime.GOOS == "windows" {
		t.Logf("skipping strict POSIX 0640 permission assertion on Windows NTFS (got %04o)", info.Mode().Perm())
	} else if info.Mode().Perm() != 0640 {
		t.Fatalf("expected POSIX mode 0640, got %04o", info.Mode().Perm())
	}
}
func TestLiveProtocolValidationAndRace(t *testing.T) {
	m := mockEngine()
	root := t.TempDir()
	p := filepath.Join(root, "a.yml")
	os.WriteFile(p, canonical(m.cfg), 0600)
	f := &fakeDSP{cfg: m.cfg, path: p, reject: true}
	l := live{root: root, addr: f.server(t)}
	s, e := l.snapshot()
	if e != nil {
		t.Fatal(e)
	}
	v, _ := inspect(s.cfg, s.path)
	in := intent(v)
	in.Bands[0].Gain = 1
	next, _ := merge(s.cfg, s.path, in)
	if _, e = l.apply(s, next); e == nil {
		t.Fatal("validation was ignored")
	}
	f.mu.Lock()
	f.reject = false
	f.changeBeforeSet = true
	f.mu.Unlock()
	if _, e = l.apply(s, next); !errors.Is(e, errConflict) {
		t.Fatal("external profile change not detected", e)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writes != 0 {
		t.Fatal("unexpected write")
	}
}

func TestAdditionalFilterRoundTrip(t *testing.T) {
	for _, typ := range []string{"Highpass", "Lowpass", "Notch", "Bandpass"} {
		t.Run(typ, func(t *testing.T) {
			m := mockEngine()
			a := &app{engine: m, preview: true, data: t.TempDir()}
			orig := canonical(m.cfg)
			v := getView(t, a)
			in := intent(v)
			in.Bands = append(in.Bands, Band{Type: typ, Freq: 1000, Gain: 0, Q: 0.707, On: true})
			bad := in
			bad.Bands = append([]Band{}, in.Bands...)
			bad.Bands[len(bad.Bands)-1].Gain = 3
			if _, e := merge(m.cfg, m.path, bad); e == nil {
				t.Fatal("accepted gain for gainless filter")
			}
			w := req(t, a.mutate, "POST", "/api/apply", in, true)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			v = getView(t, a)
			last := v.Bands[len(v.Bands)-1]
			if last.Type != typ || last.Gain != 0 || !last.On || last.Q != 0.707 {
				t.Fatal(last)
			}
			p := asObj(asObj(asObj(m.cfg["filters"])[last.ID])["parameters"])
			if _, ok := p["gain"]; ok {
				t.Fatal("invalid DSP gain key")
			}
			var old obj
			json.Unmarshal(orig, &old)
			if !reflect.DeepEqual(asObj(old["filters"])["Highpass"], asObj(m.cfg["filters"])["Highpass"]) || !reflect.DeepEqual(asList(old["pipeline"])[:2], asList(m.cfg["pipeline"])[:2]) || !reflect.DeepEqual(old["devices"], m.cfg["devices"]) {
				t.Fatal("existing audio routing or HPF changed")
			}
			a.lastWrite = time.Time{}
			in = intent(v)
			in.Bands[len(in.Bands)-1].On = false
			w = req(t, a.mutate, "POST", "/api/apply", in, true)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			v = getView(t, a)
			if v.Bands[len(v.Bands)-1].On {
				t.Fatal("bypass not retained")
			}
			a.lastWrite = time.Time{}
			w = req(t, a.mutate, "POST", "/api/save", intent(v), true)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			if *getView(t, a).Dirty {
				t.Fatal("save did not persist")
			}
		})
	}
}

func TestPreviewDefaultEightFlat(t *testing.T) {
	m := previewEngine()
	v, _ := inspect(m.cfg, m.path)
	if !v.Editable || len(v.Bands) != 8 {
		t.Fatal(v)
	}
	for i, b := range v.Bands {
		if b.Gain != 0 || b.Type != "Peaking" || !b.On || b.Q != 1.4 || i > 0 && b.Freq <= v.Bands[i-1].Freq {
			t.Fatal(b)
		}
	}
	s, _ := m.snapshot()
	if *s.dirty {
		t.Fatal("preview starts dirty")
	}
}

func TestValidationFloatNoise(t *testing.T) {
	a := obj{"gain": 10.442943396935096, "devices": obj{"channels": float64(2)}}
	b := obj{"gain": 10.442943396935095, "devices": obj{"channels": float64(2)}}
	if !matchesCandidate(a, b) {
		t.Fatal("float roundtrip rejected")
	}
	b["gain"] = 10.45
	if matchesCandidate(a, b) || difference(a, b, "config") != "config.gain" {
		t.Fatal("real change accepted")
	}
}

func TestActivePresetPersistence(t *testing.T) {
	a := &app{engine: mockEngine(), data: t.TempDir()}
	p := obj{"bands": []any{obj{"type": "Peaking", "freq": 1000, "gain": -2, "q": 1, "on": true}}}
	if v := getView(t, a); v.ActivePreset != "Default" {
		t.Fatal(v.ActivePreset)
	}
	for _, name := range []string{"Car", "Custom"} {
		if w := req(t, a.presets, "POST", "/api/presets?name="+name, p, true); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	os.WriteFile(filepath.Join(a.data, "last-preset.json"), []byte(`{"name":"Car","profile":"old"}`), 0600)
	if v := getView(t, a); v.ActivePreset != "Car" {
		t.Fatal("migration", v.ActivePreset)
	}
	in := intent(getView(t, a))
	name := "Custom"
	in.Preset = &name
	in.Bands[0].Gain = 3
	if w := req(t, a.mutate, "POST", "/api/apply", in, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	// New app instance reads the same active name despite edited curve.
	b := &app{engine: a.engine, data: a.data}
	if v := getView(t, b); v.ActivePreset != "Custom" {
		t.Fatal(v.ActivePreset)
	}
	file := filepath.Join(a.data, "active-preset.json")
	info, e := os.Stat(file)
	if e != nil { t.Fatal(e) }
	if e := b.setActivePreset("Custom"); e != nil { t.Fatal(e) }
	after, e := os.Stat(file)
	if e != nil || !os.SameFile(info, after) { t.Fatal("same-name selection rewrote disk") }
	if w := req(t, b.presets, "PATCH", "/api/presets?name=Custom", obj{"name":"Renamed"}, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := getView(t, b); v.ActivePreset != "Renamed" { t.Fatal(v.ActivePreset) }
	if w := req(t, b.presets, "DELETE", "/api/presets?name=Renamed", nil, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := getView(t, b); v.ActivePreset != "Default" { t.Fatal(v.ActivePreset) }
}

func TestLevelsControlURLProxy(t *testing.T) {
	var gotMethod, gotHeader string
	var status int = 200
	var payload string = `{"success":true,"audio":{"left":-12.5,"right":-11.0}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotHeader = r.Header.Get("X-Camilla-Control")
		w.WriteHeader(status)
		w.Write([]byte(payload))
	}))
	defer srv.Close()

	a := &app{engine: mockEngine(), data: t.TempDir(), controlURL: srv.URL}
	if w := req(t, a.levels, "POST", "/api/levels", nil, false); w.Code != 405 {
		t.Fatalf("expected 405 for POST, got %d", w.Code)
	}
	w := req(t, a.levels, "GET", "/api/levels", nil, false)
	if w.Code != 200 {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if gotMethod != "POST" || gotHeader != "1" {
		t.Fatalf("unexpected upstream request: method=%q X-Camilla-Control=%q", gotMethod, gotHeader)
	}
	var out struct {
		Levels []float64 `json:"levels"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Levels) != 2 || out.Levels[0] != -12.5 || out.Levels[1] != -11.0 {
		t.Fatalf("unexpected levels response: %s", w.Body.String())
	}

	payload = `{"success":false,"audio":{}}`
	if w := req(t, a.levels, "GET", "/api/levels", nil, false); w.Code != 503 {
		t.Fatalf("expected 503 on unsuccessful upstream, got %d", w.Code)
	}
}
