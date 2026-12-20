package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/JHK/work-cli/internal/worktree"
)

type Config struct {
	Integrations []worktree.IntegrationName
	Worktree     Worktree
	Beads        Beads
	Claude       Claude
}

const (
	defaultTicket = "{{.ID}}{{with .Slug}}-{{.}}{{end}}"

	dirKey         = "worktree.directory"
	beadsBranchKey = "beads.branch"
)

var defaultBeads = Beads{BranchPattern: mustBeValidDefault("pattern", defaultTicket, parsePattern, (*Pattern).compileMatcher)}

func Default() Config {
	return Config{
		Worktree: defaultWorktree,
		Beads:    defaultBeads,
		Claude:   defaultClaude,
	}
}

// Load answers with the defaults where the settings file is not there.
func Load() (Config, error) {
	c := Default()
	path := UserFile()
	if path != "" {
		if err := decodeOver(path, &c); err != nil {
			return Config{}, err
		}
	}
	if key, err := c.validateAndResolve(); err != nil {
		return Config{}, fmt.Errorf("%s: %s: %w", path, key, err)
	}
	return c, nil
}

// UserFile need not exist, and is empty on a machine with nowhere to keep one.
func UserFile() string {
	// Not os.UserConfigDir, which reads XDG_CONFIG_HOME on Unix alone.
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "work", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "work", "config.toml")
}

func decodeOver(path string, c *Config) error {
	md, err := toml.DecodeFile(path, c)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return fmt.Errorf("%s: unknown setting %s", path, undecoded[0])
	}
	// toml matches a key to its field in any case, so two spellings would race to set it.
	for _, key := range md.Keys() {
		if name := key.String(); name != strings.ToLower(name) {
			return fmt.Errorf("%s: unknown setting %s", path, name)
		}
	}
	return nil
}

func (c *Config) validateAndResolve() (atFault string, _ error) {
	if err := c.validateIntegrations(); err != nil {
		return integrationsKey, err
	}
	c.Integrations = c.switchedOnInKnownOrder()
	if err := c.Beads.BranchPattern.compileMatcher(); err != nil {
		return beadsBranchKey, err
	}
	if err := c.Claude.validate(); err != nil {
		return commandKey, err
	}
	if err := c.Worktree.validate(); err != nil {
		return dirKey, err
	}
	return "", nil
}
