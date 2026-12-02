package netbird

import (
	"errors"
	"io"
	"strings"

	"NanoKVM-Server/proto"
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

// installPackage installs the pinned package. A variable so the tests need
// neither the network nor apk.
var installPackage = install

// handlers are one for the process, as the lock in them is.
var handlers = vpn.NewHandlers(vpn.Provider{
	Daemon:    &addon.NetBird,
	CLI:       NewCli(),
	Installed: isInstalled,
	Install:   func() error { return installPackage() },
	Spec:      addonSpec,
	Binaries:  func() []string { return []string{NetbirdPath} },
	Newest: func() (string, string) {
		version, fromIndex := latestRelease()
		if fromIndex {
			return version, "newest in Alpine's index"
		}
		return version, "pinned release"
	},
})

func NewService() *Service {
	return &Service{Handlers: handlers}
}

// ConnectAtBoot brings NetBird up after a boot that started it.
func ConnectAtBoot() { handlers.ConnectAtBoot() }

// Login joins with {setupKey}, or with an empty body starts an SSO login and
// returns its URL. The key is never logged.
func (s *Service) Login(c *gin.Context) {
	var rsp proto.Response
	var req proto.NetbirdLoginReq

	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}
	key := ""
	if strings.TrimSpace(req.SetupKey) != "" {
		var err error
		if key, err = NormalizeSetupKey(req.SetupKey); err != nil {
			rsp.ErrRsp(c, -1, err.Error())
			return
		}
	}

	// The check, the start and the join hold the lock together.
	defer addon.LockVPN()()
	if vpn.Refuse(c, addon.NetBird) {
		return
	}

	cli := NewCli()
	if !addon.Running(addon.NetBird) {
		if err := cli.Start(); err != nil {
			rsp.ErrRsp(c, -1, vpn.Message("start failed", err))
			return
		}
	}

	if key != "" {
		if err := cli.JoinWithSetupKey(key); err != nil {
			log.Errorf("failed to join netbird with a setup key: %s", err)
			rsp.ErrRsp(c, -2, vpn.Message("join failed", err))
			return
		}
		rsp.OkRspWithData(c, &proto.VpnLoginRsp{})
		return
	}

	url, err := cli.LoginSSO()
	if err != nil {
		log.Errorf("failed to start the netbird sso login: %s", err)
		rsp.ErrRsp(c, -2, vpn.Message("login failed", err))
		return
	}
	rsp.OkRspWithData(c, &proto.VpnLoginRsp{Url: url})
}

// Logout is netbird deregister: it removes the peer from the account. The page
// warns before it calls this.
func (s *Service) Logout(c *gin.Context) {
	var rsp proto.Response

	if err := NewCli().Deregister(); err != nil {
		log.Errorf("failed to deregister netbird: %s", err)
		rsp.ErrRsp(c, -1, vpn.Message("deregister failed", err))
		return
	}
	rsp.OkRsp(c)
}

// GetStatus asks the CLI only while the daemon runs; without it the CLI would
// only fail to connect.
func (s *Service) GetStatus(c *gin.Context) {
	var rsp proto.Response

	st := proto.VpnStatus{State: proto.VpnNotInstall}
	if isInstalled() {
		st = proto.VpnStatus{State: proto.VpnNotRunning}
		if addon.Running(addon.NetBird) {
			if nb, err := NewCli().Status(); err != nil {
				log.Debugf("failed to get netbird status: %s", err)
			} else if st, err = toVpnStatus(nb); err != nil {
				log.Errorf("%s", err)
				rsp.ErrRsp(c, -1, err.Error())
				return
			}
		}
	}

	vpn.Fill(&st, addon.NetBird)
	rsp.OkRspWithData(c, &st)
}

// GetUpdate reports the installed version, the pinned one, and the newest an
// update installs: the pin, or the build in Alpine's v3.24 index when the last
// look at it found a newer one. It never waits on the network: a look older
// than indexCheckEvery starts a new one in the background, and the page sees
// its answer on its next visit. An install older than the pin is offered the
// pin, and one that is the latest or newer is offered nothing and keeps
// running as it is.
func (s *Service) GetUpdate(c *gin.Context) {
	var rsp proto.Response

	if !isInstalled() {
		rsp.ErrRsp(c, -1, "netbird is not installed")
		return
	}
	current, err := NewCli().Version()
	if err != nil {
		rsp.ErrRsp(c, -1, vpn.Message("version failed", err))
		return
	}
	checkIndexSoon()
	latest, _ := latestRelease()
	rsp.OkRspWithData(c, &proto.VpnUpdateRsp{Current: current, Latest: latest, Pinned: Version})
}
