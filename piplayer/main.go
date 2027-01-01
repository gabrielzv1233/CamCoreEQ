package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var errConflict = errors.New("Active DSP profile or configuration changed. Reload before applying; your draft has not been discarded.")
var errDisk = errors.New("Profile file changed on disk. Reload before saving.")

const maxBody = 1 << 20

type snapshot struct {
	cfg   obj
	path  string
	disk  string
	dirty *bool
	state any
}
type engine interface {
	snapshot() (snapshot, error)
	apply(snapshot, obj) (snapshot, error)
	save(snapshot) (snapshot, error)
}
type live struct {
	root string
	addr string
}

func (l live) dial() (*dspConn, error) {
	a := l.addr
	if a == "" {
		a = "127.0.0.1:1234"
	}
	return connectDSP(a)
}

func textValue(r json.RawMessage) (string, error) {
	var s string
	if e := json.Unmarshal(r, &s); e != nil {
		return "", e
	}
	return s, nil
}
func queryString(c *dspConn, n string, a any) (string, error) {
	r, e := c.call(n, a)
	if e != nil {
		return "", e
	}
	return textValue(r)
}
func (l live) file(p string) (string, []byte, os.FileInfo, error) {
	if !filepath.IsAbs(p) {
		return "", nil, nil, errors.New("active profile has no absolute file path")
	}
	root, e := filepath.EvalSymlinks(l.root)
	if e != nil {
		return "", nil, nil, e
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return "", nil, nil, e
	}
	p = filepath.Clean(p)
	rel, e := filepath.Rel(root, p)
	if e != nil || rel == "." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || rel == ".." {
		return "", nil, nil, errors.New("profile outside allowed config directory")
	}
	if ext := strings.ToLower(filepath.Ext(p)); ext != ".yml" && ext != ".yaml" {
		return "", nil, nil, errors.New("profile is not a YAML file")
	}
	real, e := filepath.EvalSymlinks(p)
	if e != nil || real != p {
		return "", nil, nil, errors.New("profile path is missing or uses symlinks")
	}
	info, e := os.Lstat(p)
	if e != nil || !info.Mode().IsRegular() || info.Size() > maxFrame {
		return "", nil, nil, errors.New("profile is not a bounded regular file")
	}
	b, e := os.ReadFile(p)
	return p, b, info, e
}
func (l live) read(c *dspConn, checkDisk bool) (snapshot, error) {
	var s snapshot
	p, e := queryString(c, "GetConfigFilePath", nil)
	if e != nil {
		return s, e
	}
	raw, e := queryString(c, "GetConfigJson", nil)
	if e != nil {
		return s, e
	}
	if e = json.Unmarshal([]byte(raw), &s.cfg); e != nil || s.cfg == nil {
		return s, errors.New("invalid active config")
	}
	p2, e := queryString(c, "GetConfigFilePath", nil)
	if e != nil || p2 != p {
		return s, errConflict
	}
	s.path = p
	if r, e := c.call("GetState", nil); e == nil {
		json.Unmarshal(r, &s.state)
	}
	if checkDisk {
		if _, b, _, e := l.file(p); e == nil {
			s.disk = digest(b)
			if y, e := queryString(c, "GetConfig", nil); e == nil {
				if bytes.Equal(bytes.TrimSpace(b), bytes.TrimSpace([]byte(y))) {
					d := false
					s.dirty = &d
				} else {
					a, e1 := c.call("ReadConfig", string(b))
					z, e2 := c.call("ReadConfig", y)
					if e1 == nil && e2 == nil && len(a) > 0 && len(z) > 0 && string(a) != "null" && string(z) != "null" {
						s.dirty = compareYAML(a, z)
					}
				}
			}
		}
	}
	return s, nil
}

// CamillaDSP normalizes YAML, but Rust HashMap iteration order is not stable.
// Optional Debian python3-yaml allows semantic comparison; never guess when unavailable.
func compareYAML(a, b json.RawMessage) *bool {
	if bytes.Equal(a, b) {
		d := false
		return &d
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	data, _ := json.Marshal([]json.RawMessage{a, b})
	cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-c", `import json,sys,yaml
x,y=json.load(sys.stdin)
print('same' if yaml.load(x,Loader=yaml.BaseLoader)==yaml.load(y,Loader=yaml.BaseLoader) else 'different')`)
	cmd.Stdin = bytes.NewReader(data)
	out, e := cmd.Output()
	if e != nil {
		return nil
	}
	switch strings.TrimSpace(string(out)) {
	case "same":
		d := false
		return &d
	case "different":
		d := true
		return &d
	}
	return nil
}
func (l live) snapshot() (snapshot, error) {
	c, e := l.dial()
	if e != nil {
		return snapshot{}, e
	}
	defer c.Close()
	return l.read(c, true)
}
func same(a, b snapshot) bool {
	return a.path == b.path && bytes.Equal(canonical(a.cfg), canonical(b.cfg))
}
func (l live) apply(old snapshot, next obj) (snapshot, error) {
	c, e := l.dial()
	if e != nil {
		return snapshot{}, e
	}
	defer c.Close()
	normalized, e := queryString(c, "ValidateConfigJson", string(canonical(next)))
	if e != nil {
		return snapshot{}, e
	}
	var accepted obj
	if e = json.Unmarshal([]byte(normalized), &accepted); e != nil || accepted == nil {
		return snapshot{}, errors.New("DSP validation returned no normalized configuration")
	}
	if !matchesCandidate(accepted, next) {
		return snapshot{}, fmt.Errorf("DSP validation changed requested or unrelated fields at %s; refusing apply", difference(accepted, next, "config"))
	}

	fresh, e := l.read(c, false)
	if e != nil {
		return snapshot{}, e
	}
	if !same(old, fresh) {
		return snapshot{}, errConflict
	}
	if _, e = c.call("SetConfigJson", string(canonical(next))); e != nil {
		return snapshot{}, e
	}
	// Engine may acknowledge before the new config is installed. Never overwrite a newer external change.
	for i := 0; i < 12; i++ {
		s, e := l.read(c, false)
		if e != nil {
			return snapshot{}, fmt.Errorf("apply acknowledged, readback unavailable: %w", e)
		}
		if s.path != old.path {
			return snapshot{}, errConflict
		}
		if matchesCandidate(s.cfg, accepted) && matchesCandidate(accepted, s.cfg) {
			if st := str(s.state); st != "Running" && st != "Paused" && st != "Inactive" {
				return snapshot{}, fmt.Errorf("apply acknowledged but engine state is %v; inspect Advanced DSP", s.state)
			}
			verified, e := l.read(c, true)
			if e != nil {
				return snapshot{}, e
			}
			if !same(verified, s) {
				return snapshot{}, errConflict
			}
			if verified.disk != old.disk {
				return snapshot{}, errDisk
			}
			return verified, nil
		}
		if !same(s, old) {
			return snapshot{}, errors.New("apply acknowledged but readback differs; inspect Advanced DSP before retrying")
		}
		time.Sleep(120 * time.Millisecond)
	}
	return snapshot{}, errors.New("apply acknowledged but configuration was not confirmed")
}

// CamillaDSP may insert null/default fields. Validate the edited values and preserved sections.
func matchesCandidate(got, want obj) bool { return subset(got, want) }
func subset(got, want any) bool {
	switch w := want.(type) {
	case map[string]any:
		g := asObj(got)
		if g == nil {
			return false
		}
		for k, v := range w {
			if v == nil {
				if g[k] != nil {
					return false
				}
				continue
			}
			if !subset(g[k], v) {
				return false
			}
		}
		for k, v := range g {
			if _, ok := w[k]; !ok && v != nil && !(k == "bypassed" && !boolFlag(v)) {
				return false
			}
		}
		return true
	case float64:
		g, ok := got.(float64)
		return ok && math.Abs(g-w) <= 1e-12*math.Max(1, math.Abs(w))
	case []any:
		g := asList(got)
		if len(g) != len(w) {
			return false
		}
		for i, v := range w {
			if !subset(g[i], v) {
				return false
			}
		}
		return true
	default:
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		return bytes.Equal(a, b)
	}
}
func difference(got, want any, path string) string {
	if subset(got, want) {
		return ""
	}
	switch w := want.(type) {
	case map[string]any:
		g := asObj(got)
		if g == nil {
			return path
		}
		for k, v := range w {
			if d := difference(g[k], v, path+"."+k); d != "" {
				return d
			}
		}
		for k, v := range g {
			if _, ok := w[k]; !ok && v != nil && !(k == "bypassed" && !boolFlag(v)) {
				return path + "." + k
			}
		}
	case []any:
		g := asList(got)
		if len(g) == len(w) {
			for i, v := range w {
				if d := difference(g[i], v, fmt.Sprintf("%s[%d]", path, i)); d != "" {
					return d
				}
			}
		}
	}
	return path
}
func atomicWrite(path string, b []byte, mode os.FileMode) error {
	return atomicWriteOwned(path, b, mode, nil)
}
func atomicWriteOwned(path string, b []byte, mode os.FileMode, owner os.FileInfo) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".camcoreeq-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if owner != nil {
		if e = preserveOwner(f, owner); e != nil {
			return e
		}
	}
	if e = f.Chmod(mode.Perm()); e != nil {
		return e
	}
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	if runtime.GOOS == "linux" {
		if d, e := os.Open(filepath.Dir(path)); e == nil {
			defer d.Close()
			return d.Sync()
		}
	}
	return nil
}
func (l live) save(old snapshot) (snapshot, error) {
	if old.disk == "" {
		return snapshot{}, errors.New("no verified active profile file; use Advanced DSP")
	}
	c, e := l.dial()
	if e != nil {
		return snapshot{}, e
	}
	defer c.Close()
	y, e := queryString(c, "GetConfig", nil)
	if e != nil {
		return snapshot{}, e
	}
	if _, e = c.call("ValidateConfig", y); e != nil {
		return snapshot{}, e
	}
	fresh, e := l.read(c, false)
	if e != nil || !same(old, fresh) {
		return snapshot{}, errConflict
	}
	p, b, info, e := l.file(old.path)
	if e != nil {
		return snapshot{}, e
	}
	if digest(b) != old.disk {
		return snapshot{}, errDisk
	}
	// Save the exact engine-serialized YAML, not browser config. Backup is a separate file.
	backup := p + ".camcoreeq-" + time.Now().UTC().Format("20060102T150405.000000000") + ".bak"
	if e = atomicWriteOwned(backup, b, info.Mode(), info); e != nil {
		return snapshot{}, e
	}
	_, b2, _, e := l.file(p)
	if e != nil || digest(b2) != old.disk {
		return snapshot{}, errDisk
	}
	latest, e := l.read(c, false)
	if e != nil || !same(old, latest) {
		return snapshot{}, errConflict
	}
	if e = atomicWriteOwned(p, []byte(y), info.Mode(), info); e != nil {
		return snapshot{}, e
	}
	s, e := l.read(c, true)
	if e != nil {
		return snapshot{}, fmt.Errorf("file written; verification failed: %w", e)
	}
	if !same(s, old) || s.disk != digest([]byte(y)) {
		return snapshot{}, errors.New("file written but concurrent change detected; inspect profile and backup")
	}
	return s, nil
}

type mock struct {
	cfg   obj
	path  string
	saved obj
}

func mockEngine() *mock {
	var c obj
	json.Unmarshal([]byte(`{"devices":{"samplerate":44100,"chunksize":512,"enable_rate_adjust":false,"capture":{"type":"Alsa","channels":2,"device":"hw:Loopback,1,0","format":"S16_LE"},"playback":{"type":"Alsa","channels":2,"device":"plughw:Headphones,0","format":"S16_LE"}},"filters":{"preamp":{"type":"Gain","parameters":{"gain":-6,"mute":false,"inverted":false}},"Highpass":{"type":"Biquad","parameters":{"type":"Highpass","freq":70,"q":0.707}},"Bass":{"type":"Biquad","parameters":{"type":"Lowshelf","freq":85,"gain":0,"q":0.9}},"Treble":{"type":"Biquad","parameters":{"type":"Highshelf","freq":6500,"gain":0,"q":0.7}}},"mixers":{},"processors":{},"pipeline":[{"type":"Filter","channels":[0,1],"names":["preamp"]},{"type":"Filter","channels":[0,1],"names":["Highpass"],"bypassed":true},{"type":"Filter","channels":[0,1],"names":["Bass","Treble"]}]}`), &c)
	fs := asObj(c["filters"])
	p := asObj(asList(c["pipeline"])[2])
	for _, f := range []int{31, 63, 125, 250, 500, 1000, 2000, 4000, 8000, 16000} {
		name := fmt.Sprintf("EQ_%dHz", f)
		fs[name] = obj{"type": "Biquad", "parameters": obj{"type": "Peaking", "freq": float64(f), "gain": float64(0), "q": 1.4}}
		p["names"] = append(asList(p["names"]), name)
	}
	return &mock{c, "preview/default.yml", c}
}

// A clean preview starts with eight flat EQ bands; the legacy mock remains a
// fixture for tests of the existing Pi configuration.
func previewEngine() *mock {
	m := mockEngine()
	v, _ := inspect(m.cfg, m.path)
	in := Intent{Revision: v.Revision, Profile: v.Profile, Preamp: v.Preamp}
	for _, f := range []float64{31, 80, 200, 500, 1250, 3150, 8000, 16000} {
		in.Bands = append(in.Bands, Band{Type: "Peaking", Freq: f, Gain: 0, Q: 1.4, On: true})
	}
	next, err := merge(m.cfg, m.path, in)
	if err != nil {
		panic(err)
	}
	m.cfg, m.saved = next, next
	return m
}
func (m *mock) snapshot() (snapshot, error) {
	d := !bytes.Equal(canonical(m.cfg), canonical(m.saved))
	return snapshot{m.cfg, m.path, digest(canonical(m.saved)), &d, "Preview"}, nil
}
func (m *mock) apply(old snapshot, next obj) (snapshot, error) { m.cfg = next; return m.snapshot() }
func (m *mock) save(old snapshot) (snapshot, error)            { m.saved = m.cfg; return m.snapshot() }

type app struct {
	mu         sync.Mutex
	engine     engine
	preview    bool
	readOnly   bool
	data       string
	controlURL string
	lastWrite  time.Time
}

func (a *app) view(s snapshot) View {
	v, _ := inspect(s.cfg, s.path)
	v.Dirty = s.dirty
	v.Preview = a.preview
	if a.readOnly && v.Editable {
		v.Editable = false
		v.Reason = "Live writes locked for preflight. Inspect this profile before enabling writes."
	}
	v.State = s.state
	v.DiskRevision = s.disk
	v.ActivePreset = a.activePreset()
	return v
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, e error) {
	code := http.StatusUnprocessableEntity
	if errors.Is(e, errConflict) || errors.Is(e, errDisk) {
		code = http.StatusConflict
	}
	respond(w, code, obj{"error": e.Error()})
}
func parse(w http.ResponseWriter, r *http.Request, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing JSON content")
	}
	return nil
}
func writeAllowed(r *http.Request) bool {
	if r.Header.Get("X-Camilla-EQ") != "1" {
		return false
	}
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
		return false
	}
	return true
}
func (a *app) config(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		respond(w, 405, obj{"error": "GET required"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, e := a.engine.snapshot()
	if e != nil {
		respond(w, 503, obj{"error": e.Error()})
		return
	}
	respond(w, 200, a.view(s))
}
func (a *app) mutate(w http.ResponseWriter, r *http.Request) {
	if a.readOnly {
		respond(w, 403, obj{"error": "DSP writes locked"})
		return
	}
	if r.Method != "POST" || !writeAllowed(r) {
		respond(w, 403, obj{"error": "same-origin POST required"})
		return
	}
	var in Intent
	if e := parse(w, r, &in); e != nil {
		fail(w, e)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.lastWrite) < 200*time.Millisecond {
		respond(w, 429, obj{"error": "Wait for previous edit to settle"})
		return
	}
	s, e := a.engine.snapshot()
	if e != nil {
		fail(w, e)
		return
	}
	v := a.view(s)
	if in.Revision != v.Revision || in.Profile != v.Profile {
		fail(w, errConflict)
		return
	}
	if in.DiskRevision != s.disk {
		fail(w, errDisk)
		return
	}
	if !v.Editable {
		fail(w, errors.New(v.Reason))
		return
	}
	if in.Preset != nil && !strings.HasSuffix(r.URL.Path, "/save") && !a.presetExists(*in.Preset) {
		fail(w, errors.New("selected preset no longer exists"))
		return
	}
	a.lastWrite = time.Now()
	if strings.HasSuffix(r.URL.Path, "/save") {
		if in.DiskRevision == "" || s.disk != in.DiskRevision {
			fail(w, errDisk)
			return
		}
		s, e = a.engine.save(s)
	} else {
		var next obj
		next, e = merge(s.cfg, s.path, in)
		if e == nil {
			if !bytes.Equal(canonical(s.cfg), canonical(next)) { s, e = a.engine.apply(s, next) }
		}
	}
	if e != nil {
		fail(w, e)
		return
	}
	if in.Preset != nil && !strings.HasSuffix(r.URL.Path, "/save") {
		if e = a.setActivePreset(*in.Preset); e != nil {
			fail(w, fmt.Errorf("DSP applied but active preset could not be recorded: %w", e))
			return
		}
	}
	respond(w, 200, a.view(s))
}

var validName = regexp.MustCompile(`^[\pL\pN _.-]{1,64}$`)

// One authoritative selection, independent of whether the live EQ matches a saved curve.
func (a *app) presetExists(name string) bool {
	if name == "Default" { return true }
	if !validName.MatchString(name) || name == "." || name == ".." || strings.EqualFold(name, "Default") { return false }
	i, e := os.Lstat(filepath.Join(a.data, "presets", name+".json"))
	return e == nil && i.Mode().IsRegular() && i.Size() <= maxBody
}

func (a *app) activePreset() string {
	for _, file := range []string{"active-preset.json", "last-preset.json"} {
		b, e := os.ReadFile(filepath.Join(a.data, file))
		if e != nil { continue }
		var m map[string]string
		if json.Unmarshal(b, &m) == nil && a.presetExists(m["name"]) { return m["name"] }
		// An existing new selection record supersedes the legacy record.
		if file == "active-preset.json" { break }
	}
	return "Default"
}

func (a *app) setActivePreset(name string) error {
	if !a.presetExists(name) { return errors.New("selected preset no longer exists") }
	path := filepath.Join(a.data, "active-preset.json")
	b := canonical(obj{"name": name})
	if old, e := os.ReadFile(path); e == nil && bytes.Equal(old, b) { return nil }
	if e := os.MkdirAll(a.data, 0700); e != nil { return e }
	return atomicWrite(path, b, 0600)
}

func (a *app) presets(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	name := r.URL.Query().Get("name")
	dir := filepath.Join(a.data, "presets")
	if name != "" && (!validName.MatchString(name) || name == "." || name == "..") {
		fail(w, errors.New("invalid preset name"))
		return
	}
	if strings.EqualFold(name, "Default") {
		respond(w, 403, obj{"error": "Default is a protected factory preset"})
		return
	}
	path := filepath.Join(dir, name+".json")
	if r.Method == "GET" {
		if name == "" {
			items, e := os.ReadDir(dir)
			if e != nil && !os.IsNotExist(e) {
				fail(w, e)
				return
			}
			names := []string{}
			for _, i := range items {
				if !i.Type().IsRegular() || !strings.HasSuffix(i.Name(), ".json") {
					continue
				}
				n := strings.TrimSuffix(i.Name(), ".json")
				if validName.MatchString(n) && !strings.EqualFold(n, "Default") {
					names = append(names, n)
				}
			}
			respond(w, 200, names)
			return
		}
		if i, e := os.Lstat(path); e != nil || !i.Mode().IsRegular() || i.Size() > maxBody {
			respond(w, 404, obj{"error": "preset unavailable"})
			return
		}
		b, e := os.ReadFile(path)
		if e != nil {
			fail(w, e)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
		return
	}
	if !writeAllowed(r) || name == "" {
		respond(w, 403, obj{"error": "same-origin mutation and name required"})
		return
	}
	if r.Method == "PATCH" {
		var in struct { Name string `json:"name"` }
		if e := parse(w, r, &in); e != nil { fail(w, e); return }
		if !validName.MatchString(in.Name) || in.Name == "." || in.Name == ".." || strings.EqualFold(in.Name, "Default") || !a.presetExists(name) {
			fail(w, errors.New("invalid preset rename")); return
		}
		active := a.activePreset() == name
		if e := os.Rename(path, filepath.Join(dir, in.Name+".json")); e != nil { fail(w, e); return }
		if active {
			if e := a.setActivePreset(in.Name); e != nil { fail(w, e); return }
		}
		respond(w, 200, obj{"activePreset": a.activePreset()})
		return
	}
	if r.Method == "DELETE" {
		active := a.activePreset() == name
		if e := os.Remove(path); e != nil {
			fail(w, e)
			return
		}
		if active {
			if e := a.setActivePreset("Default"); e != nil { fail(w, e); return }
		}
		respond(w, 200, obj{"deleted": name, "activePreset": a.activePreset()})
		return
	}
	if r.Method != "POST" {
		respond(w, 405, obj{"error": "method not allowed"})
		return
	}
	var value obj
	if e := parse(w, r, &value); e != nil {
		fail(w, e)
		return
	}
	if len(asList(value["bands"])) > 64 || asList(value["bands"]) == nil {
		fail(w, errors.New("invalid EQ-only preset"))
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		fail(w, e)
		return
	}
	if e := atomicWrite(path, canonical(value), 0600); e != nil {
		fail(w, e)
		return
	}
	respond(w, 200, obj{"saved": name})
}
func main() {
	preview := flag.Bool("preview", false, "isolated in-memory simulated DSP")
	enableWrites := flag.Bool("enable-writes", false, "allow live DSP mutations after preflight")
	addr := flag.String("listen", "127.0.0.1:8080", "loopback HTTP address")
	dspAddr := flag.String("dsp", "127.0.0.1:1234", "CamillaDSP WebSocket address")
	controlURL := flag.String("control", "http://127.0.0.1:8081/control/api/levels", "PiPlayer levels endpoint URL")
	root := flag.String("configs", "/home/dsp/camilladsp/configs", "allowed profile directory")
	data := flag.String("data", "./data", "editor state storage")
	web := flag.String("web", "./web", "frontend directory")
	flag.Parse()
	if !strings.HasPrefix(*addr, "127.0.0.1:") {
		log.Fatal("only loopback listeners allowed")
	}
	var e engine = live{root: *root, addr: *dspAddr}
	if *preview {
		e = previewEngine()
		if *data == "./data" {
			*data = "./preview-data"
		}
	}
	a := &app{engine: e, preview: *preview, data: *data, controlURL: *controlURL, readOnly: !*preview && !*enableWrites}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/config", a.config)
	mux.HandleFunc("/api/levels", a.levels)
	mux.HandleFunc("/api/apply", a.mutate)
	mux.HandleFunc("/api/save", a.mutate)
	mux.HandleFunc("/api/presets", a.presets)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/index.html" && r.URL.Path != "/adapter.js" && r.URL.Path != "/integration.css" {
			http.NotFound(w, r)
			return
		}
		p := r.URL.Path
		if p == "/" {
			p = "/index.html"
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(*web, strings.TrimPrefix(p, "/")))
	})
	srv := &http.Server{Addr: *addr, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	log.Printf("CamCoreEQ on http://%s (preview=%v)", *addr, *preview)
	log.Fatal(srv.ListenAndServe())
}
