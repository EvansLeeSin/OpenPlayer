package main

import (
	"net/http"
	"testing"
)

func TestProxyTransport(t *testing.T) {
	for _, ok := range []string{"", "http://192.168.1.2:7890", "socks5://192.168.1.2:7891", "http://u:p@h:1"} {
		if _, err := proxyTransport(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"192.168.1.2:7890", "ftp://h:1", "http://"} {
		if _, err := proxyTransport(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	tr, _ := proxyTransport("http://10.0.0.1:7890")
	req, _ := http.NewRequest("GET", "https://api.themoviedb.org/3", nil)
	if u, _ := tr.Proxy(req); u == nil || u.Host != "10.0.0.1:7890" {
		t.Errorf("proxy = %v", u)
	}
	if redactProxy("http://user:pw@h:1") != "http://%2A%2A%2A@h:1" {
		t.Errorf("redact = %s", redactProxy("http://user:pw@h:1"))
	}
}
