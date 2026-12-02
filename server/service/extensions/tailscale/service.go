package tailscale

import (
	"NanoKVM-Server/proto"
	installer "NanoKVM-Server/service/addons/install"
	"NanoKVM-Server/service/extensions/addon"
	"NanoKVM-Server/service/extensions/vpn"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// Service is the add-on's routes: the ones it shares with the other VPN, and
// its own.
type Service struct {
	*vpn.Handlers
}

// Variables rather than constants so the tests can point them at a scratch
// root. On a distribution image both are links into the add-on on /data.
var (
	TailscalePath  = "/usr/bin/tailscale"
	TailscaledPath = "/usr/sbin/tailscaled"
)

// installPackage installs the pinned release. A variable so the tests need no
// network.
var installPackage = install

// addonSpec is what Tailscale needs back from the root filesystem after a new
// image: its two binaries in their usual places and its boot script while it is
// enabled. Its login is already on /data, where S98tailscaled keeps it. The
// links name the binaries in the add-on's image while it is one.
func addonSpec() addon.Spec {
	return spec(func(f string) string { return installer.LinkFile(addon.Tailscale.Name, f) })
}

// spec is addonSpec with the links' files named by file. A plain install
// records plain names before the image it replaces, if any, goes.
func spec(file func(string) string) addon.Spec {
	return addon.Spec{
		Name: addon.Tailscale.Name,
		Links: []addon.Link{
			{Path: "/usr/bin/tailscale", File: file("tailscale")},
			{Path: "/usr/sbin/tailscaled", File: file("tailscaled")},
		},
		Initd: addon.Tailscale.Initd,
	}
}

// handlers are one for the process, as the lock in them is.
var handlers = vpn.NewHandlers(vpn.Provider{
	Daemon:    &addon.Tailscale,
	CLI:       NewCli(),
	Installed: isInstalled,
	Install:   func() error { return installPackage() },
	Spec:      addonSpec,
	Binaries:  func() []string { return []string{TailscalePath, TailscaledPath} },
	Newest:    func() (string, string) { return Version, "pinned release" },
})

func NewService() *Service {
	return &Service{Handlers: handlers}
}

// ConnectAtBoot brings Tailscale up after a boot that started it.
func ConnectAtBoot() { handlers.ConnectAtBoot() }

func (s *Service) Login(c *gin.Context) {
	var rsp proto.Response

	// The check, the start and the login hold the lock together.
	defer addon.LockVPN()()
	if vpn.Refuse(c, addon.Tailscale) {
		return
	}

	cli := NewCli()
	status, err := cli.Status()
	if err != nil {
		if err := cli.Start(); err != nil {
			rsp.ErrRsp(c, -1, vpn.Message("start failed", err))
			return
		}
		status, err = cli.Status()
	}

	if err != nil {
		log.Errorf("failed to get tailscale status: %s", err)
		rsp.ErrRsp(c, -1, vpn.Message("unknown status", err))
		return
	}

	if status.BackendState == "Running" {
		rsp.OkRspWithData(c, &proto.VpnLoginRsp{})
		return
	}

	url, err := cli.Login()
	if err != nil {
		log.Errorf("failed to run tailscale login: %s", err)
		rsp.ErrRsp(c, -2, vpn.Message("login failed", err))
		return
	}

	rsp.OkRspWithData(c, &proto.VpnLoginRsp{Url: url})
	log.Debugf("tailscale login url: %s", url)
}

func (s *Service) Logout(c *gin.Context) {
	var rsp proto.Response

	if err := NewCli().Logout(); err != nil {
		log.Errorf("failed to run tailscale logout: %s", err)
		rsp.ErrRsp(c, -1, vpn.Message("logout failed", err))
		return
	}

	rsp.OkRsp(c)
	log.Debugf("tailscale logout successfully")
}

func (s *Service) GetStatus(c *gin.Context) {
	var rsp proto.Response

	st := proto.VpnStatus{State: proto.VpnNotInstall}
	if isInstalled() {
		st = proto.VpnStatus{State: proto.VpnNotRunning}
		cli := NewCli()
		if ts, err := cli.Status(); err != nil {
			log.Debugf("failed to get tailscale status: %s", err)
		} else if st, err = toVpnStatus(ts); err != nil {
			log.Errorf("%s", err)
			rsp.ErrRsp(c, -1, err.Error())
			return
		} else if server := cachedLoginServer(cli); !IsDefaultLoginServer(server) {
			st.LoginServer = server
		}
	}

	vpn.Fill(&st, addon.Tailscale)
	rsp.OkRspWithData(c, &st)
}

// GetUpdate reports the installed version and the pinned one, which is the
// update on offer. It asks no server: an install from before the pin, of the
// release the package server called latest then, is offered the pin when it
// is older and nothing when it is the pin or newer, and keeps running as it
// is either way.
func (s *Service) GetUpdate(c *gin.Context) {
	var rsp proto.Response

	if !isInstalled() {
		rsp.ErrRsp(c, -1, "tailscale is not installed")
		return
	}

	current, err := NewCli().Version()
	if err != nil {
		rsp.ErrRsp(c, -1, vpn.Message("version failed", err))
		return
	}

	rsp.OkRspWithData(c, &proto.VpnUpdateRsp{Current: current, Latest: Version})
}
