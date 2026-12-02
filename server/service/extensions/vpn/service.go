package vpn

import (
	"fmt"
	"os"

	"NanoKVM-Server/proto"
	"NanoKVM-Server/service/extensions/addon"
	"NanoKVM-Server/service/upstream"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

// CLI is what the handlers need from an add-on's command line.
type CLI interface {
	Start() error
	Stop() error
	Restart() error
	Up() error
	Down() error
	// State is the daemon's state as the page shows it. An error means the
	// daemon did not answer.
	State() (proto.VpnState, error)
	Version() (string, error)
}

// Provider is one VPN add-on.
type Provider struct {
	Daemon    *addon.Daemon
	CLI       CLI
	Installed func() bool
	// Install installs the release Newest names.
	Install func() error
	Spec    func() addon.Spec
	// Binaries are the paths Uninstall removes.
	Binaries func() []string
	// Newest is the version an update installs, and what it is, for a
	// refusal.
	Newest func() (version, what string)
}

// Handlers are the routes that Tailscale and NetBird share. Login, logout and
// status are each add-on's own.
type Handlers struct {
	p Provider
	// busy keeps install, update and uninstall apart: they share the download
	// workspace and the binaries.
	busy Busy
}

func NewHandlers(p Provider) *Handlers { return &Handlers{p: p} }

func (h *Handlers) daemon() addon.Daemon { return *h.p.Daemon }

func (h *Handlers) steps() Steps {
	cli := h.p.CLI
	return Steps{Start: cli.Start, Stop: cli.Stop, Up: cli.Up, Down: cli.Down, State: cli.State}
}

// done answers the request with success, or with what failed and why.
func (h *Handlers) done(c *gin.Context, what string, err error) {
	var rsp proto.Response
	if err != nil {
		log.Errorf("%s: %s: %s", h.daemon().Name, what, err)
		rsp.ErrRsp(c, -1, Message(what, err))
		return
	}
	rsp.OkRsp(c)
}

// guarded is done around an action under the VPN lock; see Guard.
func (h *Handlers) guarded(c *gin.Context, what string, action func() error) {
	if Guard(c, h.daemon(), what, action) {
		h.done(c, what, nil)
	}
}

// Install downloads without the VPN lock, which a download of minutes must
// not hold, and starts the daemon under it, after checking again.
func (h *Handlers) Install(c *gin.Context) {
	d := h.daemon()
	end := h.busy.Begin(c, d)
	if end == nil {
		return
	}
	defer end()

	if Refuse(c, d) {
		return
	}
	if !h.p.Installed() {
		if err := h.p.Install(); err != nil {
			h.done(c, "install failed", err)
			return
		}
		if err := StartChecked(d, h.p.CLI.Start); err != nil {
			h.done(c, d.Title+" is installed but did not start", err)
			return
		}
	}
	h.done(c, "", nil)
}

// Uninstall removes the binaries and the add-on. The login or identity on
// /data stays, so a reinstall is the same peer. A daemon that does not stop
// keeps its binaries.
func (h *Handlers) Uninstall(c *gin.Context) {
	d := h.daemon()
	end := h.busy.Begin(c, d)
	if end == nil {
		return
	}
	defer end()

	if err := h.p.CLI.Stop(); err != nil {
		h.done(c, "stop failed", err)
		return
	}
	if err := addon.SetBoot(d, false); err != nil {
		log.Errorf("failed to turn off %s at boot: %s", d.Name, err)
	}
	if addon.OnData() {
		if err := addon.Remove(h.p.Spec()); err != nil {
			log.Errorf("failed to remove the %s add-on: %s", d.Name, err)
		}
	}
	for _, path := range h.p.Binaries() {
		_ = os.Remove(path)
	}
	h.done(c, "", nil)
}

// Start starts the daemon. Start at boot is the boot route's alone, and the
// Go memory limit is the boot script's, derived from the addons group.
func (h *Handlers) Start(c *gin.Context) {
	h.guarded(c, "start failed", h.p.CLI.Start)
}

// Restart of a stopped daemon is a start, and goes through the same check.
func (h *Handlers) Restart(c *gin.Context) {
	defer addon.LockVPN()()
	if !addon.Running(h.daemon()) && Refuse(c, h.daemon()) {
		return
	}
	h.done(c, "restart failed", h.p.CLI.Restart())
}

func (h *Handlers) Stop(c *gin.Context) {
	h.done(c, "stop failed", h.p.CLI.Stop())
}

func (h *Handlers) Up(c *gin.Context) {
	h.guarded(c, h.daemon().Name+" up failed", h.p.CLI.Up)
}

func (h *Handlers) Down(c *gin.Context) {
	h.done(c, h.daemon().Name+" down failed", h.p.CLI.Down())
}

// Connect is the page's switch turned on: start the daemon if it is not
// running, then bring the network up.
func (h *Handlers) Connect(c *gin.Context) {
	h.guarded(c, "connect failed", func() error { return Connect(h.daemon(), h.steps()) })
}

// Disconnect is the switch turned off: down, then stop the daemon.
func (h *Handlers) Disconnect(c *gin.Context) {
	h.done(c, "disconnect failed", Disconnect(h.daemon(), h.steps()))
}

// ConnectAtBoot brings the VPN up after a boot that started it; see the
// function of that name.
func (h *Handlers) ConnectAtBoot() {
	if h.p.Installed() {
		ConnectAtBoot(h.daemon(), h.steps())
	}
}

// Boot turns start at boot on or off.
func (h *Handlers) Boot(c *gin.Context) {
	Boot(c, h.daemon(), h.p.Installed())
}

// Update installs the newest release over the installed one. It refuses an
// install that is as new or newer, which the update would downgrade; one whose
// version cannot be read is replaced. The login or identity stays on /data,
// and the daemon runs again only if it ran before, and only if the other VPN
// did not start meanwhile.
func (h *Handlers) Update(c *gin.Context) {
	var rsp proto.Response

	d, cli := h.daemon(), h.p.CLI
	end := h.busy.Begin(c, d)
	if end == nil {
		return
	}
	defer end()

	if !h.p.Installed() {
		rsp.ErrRsp(c, -1, d.Name+" is not installed")
		return
	}

	newest, what := h.p.Newest()
	if current, err := cli.Version(); err == nil && upstream.CompareVersions(newest, current) <= 0 {
		rsp.ErrRsp(c, -1, fmt.Sprintf("%s %s is installed, and the %s is %s", d.Name, current, what, newest))
		return
	}
	wasRunning := addon.Running(d)
	if wasRunning {
		if err := cli.Stop(); err != nil {
			h.done(c, "stop failed", err)
			return
		}
	}

	err := h.p.Install()

	if wasRunning {
		if startErr := StartChecked(d, cli.Start); startErr != nil && err == nil {
			err = startErr
		}
	}
	h.done(c, "update failed", err)
}
