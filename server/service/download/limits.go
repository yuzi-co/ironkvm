package download

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"NanoKVM-Server/utils"
)

// reservedFreeBytes is kept back so a download cannot fill the card the device
// boots from. Running out of space there takes down the whole system, not just
// the download.
const reservedFreeBytes = 256 * 1024 * 1024

// imageDir is where mountable images live. It is a variable so tests can
// point it at a temporary directory.
var imageDir = "/data"

var errNotEnoughSpace = errors.New("not enough free space for this image")

// imageClient bounds the parts of a transfer that should never take long.
//
// Deliberately no Client.Timeout: that caps the whole body, and a legitimate
// ISO can take an hour over 100M ethernet. These bound a server that never
// answers, which is the case that would otherwise hang forever.
var imageClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 imageProxy,
		DialContext:           dialImageHost,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// An image URL, or a redirect from it, must not reach the device itself or
// its link: loopback services such as the server's internal http listener,
// and link-local addresses. The check is on the address actually dialled, so
// a name that resolves to such an address is refused as well, also when its
// DNS answer changes between lookups. Private LAN addresses stay allowed: an
// image server on the LAN is the common case.
//
// A configured proxy is dialled as it is, wherever it runs: the operator chose
// it, and the proxy, not the device, then reaches the image.

var (
	imageProxyMu    sync.Mutex
	imageProxyAddrs = map[string]bool{}
)

// imageProxy returns the configured proxy for a request and remembers its
// address, so that dialImageHost lets the dial to it through.
func imageProxy(r *http.Request) (*url.URL, error) {
	proxy, err := utils.ProxyFromConfig(r)
	if err != nil || proxy == nil {
		return proxy, err
	}
	addr := proxy.Host
	if proxy.Port() == "" {
		port := "80"
		if proxy.Scheme == "https" {
			port = "443"
		} else if proxy.Scheme == "socks5" || proxy.Scheme == "socks5h" {
			port = "1080"
		}
		addr = net.JoinHostPort(proxy.Hostname(), port)
	}
	imageProxyMu.Lock()
	imageProxyAddrs[addr] = true
	imageProxyMu.Unlock()
	return proxy, nil
}

func isImageProxy(addr string) bool {
	imageProxyMu.Lock()
	defer imageProxyMu.Unlock()
	return imageProxyAddrs[addr]
}

var imageDialer = &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}

func dialImageHost(ctx context.Context, network, addr string) (net.Conn, error) {
	if isImageProxy(addr) {
		return imageDialer.DialContext(ctx, network, addr)
	}
	d := *imageDialer
	d.Control = func(_, address string, _ syscall.RawConn) error {
		return checkImageAddress(address)
	}
	return d.DialContext(ctx, network, addr)
}

// checkImageAddress refuses an address on the device or its link.
func checkImageAddress(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("image host %s is not an IP address", host)
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsMulticast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return fmt.Errorf("image host %s is on the device or its link, refused", ip)
	}
	return nil
}

// imageFilenameFromURL takes the name the image will be stored under, held to
// the same rules as an uploaded one.
func imageFilenameFromURL(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", errors.New("invalid url")
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Path == "" {
		return "", errors.New("invalid url")
	}

	filename := filepath.Base(parsed.Path)
	if err := validateISOFilename(filename); err != nil {
		return "", err
	}

	return filename, nil
}

// fitsOnDisk reports whether a body of the declared size can be stored without
// eating the reserved headroom. A size of -1 means the server did not say.
func fitsOnDisk(size int64, available int64) bool {
	if size < 0 {
		return true
	}

	return size <= available-reservedFreeBytes
}

// availableBytes reports the free space on the filesystem holding path.
func availableBytes(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, err
	}

	return int64(stat.Bavail) * int64(stat.Bsize), nil
}
