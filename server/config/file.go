package config

import (
	"errors"
	"os"
	"reflect"
	"sync"

	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"

	"NanoKVM-Server/utils/atomicfile"
)

const ConfigurationFile = "/etc/kvm/server.yaml"

var (
	// configurationFile is a variable so a test can point the saves at a
	// temporary directory. Nothing on the device changes it.
	configurationFile = ConfigurationFile

	// saveMu makes each change of server.yaml, from the read to the write, one
	// step.
	saveMu sync.Mutex

	// runMu guards the blocks of the running configuration that change while
	// the server runs (Block). It is apart from saveMu so that a reader does
	// not wait for a write to reach the card.
	runMu sync.RWMutex
)

// Read returns what server.yaml holds, without the defaults the running server
// fills in. To change it, use Update.
func Read() (*Config, error) {
	data, err := os.ReadFile(configurationFile)
	if err != nil {
		log.Errorf("failed to read config: %v", err)
		return nil, err
	}

	conf, err := Parse(data)
	if err != nil {
		log.Errorf("failed to parse config: %v", err)
		return nil, err
	}

	log.Debugf("read %s successfully", configurationFile)
	return conf, nil
}

// Parse reads server.yaml content as the server does at start, so that saving a
// setting keeps a key written in another case or a value of another type. It
// refuses content without the ports: the next start would replace the whole
// file with the defaults.
func Parse(data []byte) (*Config, error) {
	root, err := parseConfig(data)
	if err != nil {
		return nil, err
	}
	if !hasPorts(root) {
		return nil, errors.New("server.yaml does not name both ports")
	}

	var conf Config
	if err := decodeConfig(root, &conf); err != nil {
		return nil, err
	}
	conf.source = root
	return &conf, nil
}

// Encode returns the configuration as server.yaml content. The keys of the file
// it was parsed from that this server does not know are kept.
func (c *Config) Encode() ([]byte, error) {
	var out yaml.Node
	if err := out.Encode(c); err != nil {
		return nil, err
	}
	if c.source != nil {
		keepUnknown(&out, c.source, reflect.TypeOf(*c))
	}
	return yaml.Marshal(&out)
}

// Update changes server.yaml: fn changes what the file holds, and the file is
// replaced whole. Updates run one at a time, so two at once both land. Nothing
// is written when the file cannot be read or fn returns an error. The running
// configuration is left as it is.
func Update(fn func(*Config) error) error {
	return Exclusive(func() error { return update(fn) })
}

// Exclusive runs fn while nothing else changes server.yaml. It is for a caller
// that replaces the file itself; fn must not call Update.
func Exclusive(fn func() error) error {
	saveMu.Lock()
	defer saveMu.Unlock()

	return fn()
}

func update(fn func(*Config) error) error {
	conf, err := Read()
	if err != nil {
		return err
	}
	if err := fn(conf); err != nil {
		return err
	}

	data, err := conf.Encode()
	if err != nil {
		log.Errorf("failed to marshal config: %v", err)
		return err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(configurationFile); err == nil {
		mode = info.Mode().Perm()
	}
	if err := atomicfile.WriteFile(configurationFile, data, mode); err != nil {
		log.Errorf("failed to write config: %v", err)
		return err
	}

	log.Debugf("write to %s successfully", configurationFile)
	return nil
}

// Block is a part of the configuration that changes while the server runs.
type Block[T any] struct {
	field func(*Config) *T
}

// NewBlock returns the block that field points at.
func NewBlock[T any](field func(*Config) *T) Block[T] {
	return Block[T]{field}
}

// Get returns the running value.
func (b Block[T]) Get() T {
	runMu.RLock()
	defer runMu.RUnlock()

	return *b.field(GetInstance())
}

// Set saves the value to server.yaml and then applies it to the running
// configuration.
func (b Block[T]) Set(value T) error {
	return Exclusive(func() error {
		err := update(func(conf *Config) error {
			*b.field(conf) = value
			return nil
		})
		if err != nil {
			return err
		}

		runMu.Lock()
		defer runMu.Unlock()
		*b.field(GetInstance()) = value
		return nil
	})
}
