package main

import (
	"encoding/json"
	"net/http"
	"time"
)

var controlHTTP = &http.Client{Timeout: 2 * time.Second}

func (a *app) levels(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		respond(w, 405, obj{"error": "GET required"})
		return
	}
	if a.preview {
		respond(w, 200, obj{"preview": true, "levels": []any{nil, nil}, "clipped": nil})
		return
	}
	url := a.controlURL
	if url == "" {
		url = "http://127.0.0.1:8081/control/api/levels"
	}
	req, e := http.NewRequest("POST", url, nil)
	if e != nil {
		respond(w, 503, obj{"error": "levels unavailable"})
		return
	}
	req.Header.Set("X-Camilla-Control", "1")
	resp, e := controlHTTP.Do(req)
	if e != nil {
		respond(w, 503, obj{"error": "levels unavailable"})
		return
	}
	defer resp.Body.Close()
	var d struct {
		Success bool `json:"success"`
		Audio   struct {
			Left  *float64 `json:"left"`
			Right *float64 `json:"right"`
		} `json:"audio"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&d) != nil || !d.Success || d.Audio.Left == nil || d.Audio.Right == nil {
		respond(w, 503, obj{"error": "levels unavailable"})
		return
	}
	respond(w, 200, obj{"levels": []*float64{d.Audio.Left, d.Audio.Right}, "clipped": nil})
}
