package watchdog

import "NanoKVM-Server/config"

// running is config's Watchdog block, which the owner can change while the server
// runs.
var running = config.NewBlock(func(c *config.Config) *config.Watchdog { return &c.Watchdog })

// CurrentSettings returns the running watchdog settings, with the defaults
// filled in.
func CurrentSettings() config.Watchdog {
	return running.Get().WithDefaults()
}

// ApplySettings saves the settings to server.yaml and applies them to the
// running server.
func ApplySettings(s config.Watchdog) error {
	return running.Set(s)
}
