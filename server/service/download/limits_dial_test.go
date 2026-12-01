package download

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckImageAddress(t *testing.T) {
	refused := []string{
		"127.0.0.1:80", "127.1.2.3:8080", "[::1]:443", "0.0.0.0:80", "[::]:80",
		"169.254.169.254:80", "[fe80::1]:80", "224.0.0.1:80", "[::ffff:127.0.0.1]:80",
	}
	for _, a := range refused {
		if checkImageAddress(a) == nil {
			t.Errorf("%s was allowed", a)
		}
	}
	allowed := []string{"10.0.30.5:80", "192.168.1.2:8080", "[2001:db8::1]:443", "93.184.216.34:443"}
	for _, a := range allowed {
		if err := checkImageAddress(a); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
}

// A redirect to the device's loopback is refused at the dial.
func TestImageClientRefusesLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	resp, err := imageClient.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatal("the image client reached a loopback server")
	}
	if !strings.Contains(err.Error(), "refused") {
		t.Fatalf("error %v, want the address check", err)
	}
}

func TestImageProxyIsDialled(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	imageProxyMu.Lock()
	imageProxyAddrs[ln.Addr().String()] = true
	imageProxyMu.Unlock()
	t.Cleanup(func() {
		imageProxyMu.Lock()
		delete(imageProxyAddrs, ln.Addr().String())
		imageProxyMu.Unlock()
	})

	conn, err := dialImageHost(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial to the proxy: %v", err)
	}
	conn.Close()
}
