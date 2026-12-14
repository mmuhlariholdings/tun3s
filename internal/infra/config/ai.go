package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mmuhlariholdings/tun3s/internal/app"
	"github.com/mmuhlariholdings/tun3s/internal/infra/fsx"
)

// AI settings (ADR-0018): the ai: section of config.yaml holds enabled,
// provider and model; the key lives in an environment variable or a key
// file of its own, never in config.yaml.

// keyEnv names the environment variable holding each provider's key.
var keyEnv = map[string]string{"claude": "ANTHROPIC_API_KEY"}

// KeyFile is where a provider's key is kept: <config>/<provider>.key, mode
// 0600.
func (r Registry) KeyFile(provider string) string {
	return filepath.Join(r.P.Config, provider+".key")
}

// AI reads the ai: section of config.yaml. A missing section is AI off.
func (r Registry) AI() (app.AIConfig, error) {
	m, err := load(r.configFile())
	if err != nil {
		return app.AIConfig{}, err
	}
	v, ok := m["ai"]
	if !ok || v == nil {
		return app.AIConfig{}, nil
	}
	am, ok := v.(map[string]any)
	if !ok {
		return app.AIConfig{}, fmt.Errorf("%s: ai should hold enabled, provider and model", r.configFile())
	}
	var cfg app.AIConfig
	if e, ok := am["enabled"]; ok && e != nil {
		b, ok := e.(bool)
		if !ok {
			return app.AIConfig{}, fmt.Errorf("%s: ai: enabled should be true or false, not %v", r.configFile(), e)
		}
		cfg.Enabled = b
	}
	for key, dst := range map[string]*string{"provider": &cfg.Provider, "model": &cfg.Model} {
		if x, ok := am[key]; ok && x != nil {
			s, ok := x.(string)
			if !ok {
				return app.AIConfig{}, fmt.Errorf("%s: ai: %s should be a word, not %v", r.configFile(), key, x)
			}
			*dst = s
		}
	}
	if _, ok := am["key"]; ok {
		return app.AIConfig{}, fmt.Errorf("%s: ai: don't put the key in config.yaml: set %s or run tun3s ai key", r.configFile(), keyEnv["claude"])
	}
	if cfg.Provider != "" && keyEnv[cfg.Provider] == "" {
		return app.AIConfig{}, fmt.Errorf("%s: ai: unknown provider %q (tun3s knows claude)", r.configFile(), cfg.Provider)
	}
	return cfg, nil
}

// SaveAI writes the ai: section, keeping every other key of config.yaml.
func (r Registry) SaveAI(cfg app.AIConfig) error {
	m, err := load(r.configFile())
	if err != nil {
		return err
	}
	am := map[string]any{"enabled": cfg.Enabled}
	if cfg.Provider != "" {
		am["provider"] = cfg.Provider
	}
	if cfg.Model != "" {
		am["model"] = cfg.Model
	}
	m["ai"] = am
	return save(r.configFile(), m)
}

// ClearAI removes the ai: section from config.yaml, keeping every other
// key: turning AI off forgets the model and provider too.
func (r Registry) ClearAI() error {
	m, err := load(r.configFile())
	if err != nil {
		return err
	}
	if _, ok := m["ai"]; !ok {
		return nil
	}
	delete(m, "ai")
	return save(r.configFile(), m)
}

// AIKey finds a provider's key: the environment variable first, then the
// key file. It returns "" when there is none, and where the key came from.
// A key file others can read is refused, like ssh does.
func (r Registry) AIKey(provider string, getenv func(string) string) (key, source string, err error) {
	env := keyEnv[provider]
	if env == "" {
		return "", "", fmt.Errorf("unknown AI provider %q", provider)
	}
	if k := strings.TrimSpace(getenv(env)); k != "" {
		return k, env, nil
	}
	path := r.KeyFile(provider)
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o077 != 0 {
		return "", "", fmt.Errorf("%s can be read by others (mode %v): run chmod 600 on it", path, st.Mode().Perm())
	}
	b, err := fsx.ReadFile(path, 4096)
	if err != nil {
		return "", "", err
	}
	return strings.TrimSpace(string(b)), path, nil
}

// SaveAIKey writes the key file with mode 0600, or removes it when key is
// empty.
func (r Registry) SaveAIKey(provider, key string) error {
	if keyEnv[provider] == "" {
		return fmt.Errorf("unknown AI provider %q", provider)
	}
	path := r.KeyFile(provider)
	key = strings.TrimSpace(key)
	if key == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if strings.ContainsAny(key, " \t\r\n") {
		return errors.New("that doesn't look like a key: it has spaces in it")
	}
	if err := os.MkdirAll(r.P.Config, 0o755); err != nil {
		return err
	}
	return fsx.AtomicWrite(path, []byte(key+"\n"), 0o600)
}
