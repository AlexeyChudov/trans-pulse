// GPS emulator uses real API, no direct writes to storage.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var client = &http.Client{Timeout: 15 * time.Second}

func call(base, method, path, token string, body any, out any) error {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	r, e := http.NewRequest(method, base+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, e := client.Do(r)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(res.Body)
	if e != nil {
		return e
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s: %d %s", path, res.StatusCode, raw)
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}
func run() error {
	base := flag.String("url", "http://api:8080/api/v1", "API")
	mode := flag.String("mode", "normal", "normal|delay|silence")
	count := flag.Int("count", 6, "samples")
	flag.Parse()
	if *mode != "normal" && *mode != "delay" && *mode != "silence" {
		return fmt.Errorf("unknown mode")
	}
	var auth struct {
		Token string `json:"token"`
	}
	if e := call(*base, "POST", "/auth/login", "", map[string]string{"login": os.Getenv("ADMIN_LOGIN"), "password": os.Getenv("ADMIN_PASSWORD")}, &auth); e != nil {
		return e
	}
	var trips []struct {
		ID      int64 `json:"id"`
		Vehicle int64 `json:"vehicle_id"`
		Route   int64 `json:"route_id"`
	}
	if e := call(*base, "GET", "/trips?status=IN_PROGRESS&limit=5", auth.Token, nil, &trips); e != nil {
		return e
	}
	if len(trips) == 0 {
		return fmt.Errorf("no active trips; run scripts/fixture.sh")
	}
	type stop struct {
		Lat float64 `json:"latitude"`
		Lon float64 `json:"longitude"`
	}
	stops := map[int64][]stop{}
	for _, t := range trips {
		var ss []stop
		if e := call(*base, "GET", fmt.Sprintf("/routes/%d/stops", t.Route), auth.Token, nil, &ss); e != nil {
			return e
		}
		if len(ss) == 0 {
			return fmt.Errorf("route has no stops")
		}
		stops[t.Route] = ss
	}
	for i := 0; i < *count; i++ {
		if *mode == "silence" && i > 0 {
			time.Sleep(5 * time.Second)
			continue
		}
		for _, t := range trips {
			ss := stops[t.Route]
			idx := i % len(ss)
			speed := 35.
			if *mode == "delay" {
				idx = 0
				speed = 0
			}
			pos := ss[idx]
			if e := call(*base, "POST", "/telemetry", auth.Token, map[string]any{"vehicle_id": t.Vehicle, "trip_id": t.ID, "ts": time.Now().UTC(), "latitude": pos.Lat, "longitude": pos.Lon, "speed_kmh": speed}, nil); e != nil {
				return e
			}
		}
		fmt.Println("GPS sample", i+1, *mode)
		time.Sleep(5 * time.Second)
	}
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
