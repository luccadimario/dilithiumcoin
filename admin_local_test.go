package main

import (
	"net"
	"net/http/httptest"
	"testing"
)

func TestIsLocalRequest(t *testing.T) {
	cases := []struct {
		remote string
		header string
		want   bool
	}{
		{"127.0.0.1:5000", "", true},
		{"[::1]:5000", "", true},
		{"198.51.100.7:5000", "", false},
		{"10.0.0.5:5000", "", false},
		{"127.0.0.1:5000", "Cf-Connecting-Ip", false}, // Cloudflare tunnel → localhost
		{"127.0.0.1:5000", "X-Forwarded-For", false},  // nginx etc.
		{"garbage", "", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "/mine?miner=x", nil)
		r.RemoteAddr = c.remote
		if c.header != "" {
			r.Header.Set(c.header, "203.0.113.9")
		}
		if got := isLocalRequest(r); got != c.want {
			t.Errorf("remote=%s header=%q: got %v want %v", c.remote, c.header, got, c.want)
		}
	}
}

func TestAdminEndpointsRejectRemote(t *testing.T) {
	n := &Node{}
	for path, fn := range map[string]func(*httptest.ResponseRecorder, string){
		"/mine?miner=abc": func(w *httptest.ResponseRecorder, p string) {
			r := httptest.NewRequest("POST", p, nil)
			r.RemoteAddr = "198.51.100.7:4000"
			n.handleMine(w, r)
		},
		"/peers/add?addr=1.2.3.4:1701": func(w *httptest.ResponseRecorder, p string) {
			r := httptest.NewRequest("POST", p, nil)
			r.RemoteAddr = "198.51.100.7:4000"
			n.handleAddPeer(w, r)
		},
		"/peers/ban?addr=1.2.3.4": func(w *httptest.ResponseRecorder, p string) {
			r := httptest.NewRequest("POST", p, nil)
			r.RemoteAddr = "198.51.100.7:4000"
			n.handleBanPeer(w, r)
		},
		"/peers/unban?addr=1.2.3.4": func(w *httptest.ResponseRecorder, p string) {
			r := httptest.NewRequest("POST", p, nil)
			r.RemoteAddr = "198.51.100.7:4000"
			n.handleUnbanPeer(w, r)
		},
	} {
		w := httptest.NewRecorder()
		fn(w, path)
		if w.Code != 403 {
			t.Errorf("%s from remote: HTTP %d, want 403", path, w.Code)
		}
	}
}

func TestIsPubliclyRoutable(t *testing.T) {
	for ip, want := range map[string]bool{
		"100.69.2.180":   false, // CGNAT (seen on the Pi)
		"100.14.85.26":   true,  // public, just outside CGNAT
		"192.168.1.5":    false,
		"10.1.2.3":       false,
		"127.0.0.1":      false,
		"198.23.187.153": true,
	} {
		if got := isPubliclyRoutable(net.ParseIP(ip)); got != want {
			t.Errorf("%s: got %v want %v", ip, got, want)
		}
	}
}
