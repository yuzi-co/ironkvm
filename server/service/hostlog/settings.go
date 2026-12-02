package hostlog

import "NanoKVM-Server/config"

// running is config's HostLog block, which the owner can change while the server
// runs.
var running = config.NewBlock(func(c *config.Config) *config.HostLog { return &c.HostLog })

// CurrentSettings returns the running settings, with the defaults filled in.
func CurrentSettings() config.HostLog {
	return running.Get().WithDefaults()
}

// ApplySettings saves the settings to server.yaml and applies them to the
// running server.
func ApplySettings(h config.HostLog) error {
	return running.Set(h)
}
