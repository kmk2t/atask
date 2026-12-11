package item

import (
	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
)

// ThreadInput is what the thread name is decided from.
type ThreadInput struct {
	Flag string            // --thread
	Env  map[string]string // environment
	Cwd  string
	Home string
}

// ResolveThread decides the thread name: --thread, then the environment
// variable named by thread.env, then the first matching thread.rules entry.
func ResolveThread(cfg config.Config, in ThreadInput) (string, error) {
	if in.Flag != "" {
		return in.Flag, nil
	}
	if cfg.Thread.Env != "" {
		if v := in.Env[cfg.Thread.Env]; v != "" {
			return v, nil
		}
	}
	path := config.TildePath(in.Cwd, in.Home)
	for _, r := range cfg.Thread.Rules {
		if name, ok := r.Apply(path); ok {
			return name, nil
		}
	}
	hint := "pass --thread <name>"
	if cfg.Thread.Env != "" {
		hint += ", set " + cfg.Thread.Env
	}
	hint += ", or add a [[thread.rules]] entry to config.toml that matches this directory"
	return "", errs.New(errs.Usage, hint, "cannot tell which thread to use in %s", path)
}
