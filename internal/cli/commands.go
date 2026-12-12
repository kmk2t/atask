package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/item"
)

func cmdInit(c *ctx, args []string) error {
	fs := c.flags("init")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return usage("init", "too many arguments")
	}
	dir := c.cwd
	if len(pos) == 1 {
		dir = pos[0]
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(c.cwd, dir)
		}
	}
	wsDir := filepath.Join(dir, config.DirName)
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		return err
	}
	cfgPath := filepath.Join(wsDir, config.FileName)
	if _, err := os.Stat(cfgPath); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(cfgPath, []byte(config.Template), 0o644); err != nil {
			return err
		}
	}
	st, err := openStore(filepath.Join(wsDir, config.DBName))
	if err != nil {
		return err
	}
	st.Close()
	fmt.Fprintln(c.stdout, wsDir)
	return nil
}

func cmdConfig(c *ctx, args []string) error {
	fs := c.flags("config")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || pos[0] != "show" {
		return usage("config", "expected: atask config show")
	}
	if err := c.loadConfig(); err != nil {
		return err
	}
	_, cfgExists, _ := config.Load(c.ws.Config)
	thread, terr := c.thread("")
	if c.format == "json" {
		out := map[string]any{
			"workspace":     c.ws.Dir,
			"database":      c.ws.DB,
			"config_file":   c.ws.Config,
			"config_exists": cfgExists,
			"found_by":      c.ws.Source,
			"role":          c.actor(),
			"thread":        nil,
			"config":        c.cfg,
		}
		if terr == nil {
			out["thread"] = thread
		}
		return writeJSON(c.stdout, out)
	}
	t := func(p string) string { return config.TildePath(p, c.home) }
	cfgNote := ""
	if !cfgExists {
		cfgNote = " (not found; using defaults)"
	}
	if c.format == "tsv" {
		rows := [][]string{
			{"workspace", c.ws.Dir}, {"database", c.ws.DB}, {"config_file", c.ws.Config},
			{"config_exists", strconv.FormatBool(cfgExists)}, {"found_by", string(c.ws.Source)},
			{"role", c.actor()}, {"thread", thread},
		}
		for _, r := range rows {
			writeTSV(c.stdout, r...)
		}
		return nil
	}
	if terr != nil {
		thread = "(none)"
	}
	fmt.Fprintf(c.stdout, "workspace: %s (found by %s)\n", t(c.ws.Dir), c.ws.Source)
	fmt.Fprintf(c.stdout, "database:  %s\n", t(c.ws.DB))
	fmt.Fprintf(c.stdout, "config:    %s%s\n", t(c.ws.Config), cfgNote)
	fmt.Fprintf(c.stdout, "role:      %s\n", c.actor())
	fmt.Fprintf(c.stdout, "thread:    %s\n", thread)
	fmt.Fprintln(c.stdout)
	fmt.Fprint(c.stdout, c.cfg.Encode())
	return nil
}

func cmdBackup(c *ctx, args []string) error {
	fs := c.flags("backup")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usage("backup", "backup takes no positional arguments")
	}
	if err := c.open(); err != nil {
		return err
	}
	dir := filepath.Join(c.ws.Dir, backupDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	base := "atask-" + c.app.Now().Format("20060102-150405")
	path := filepath.Join(dir, base+".db")
	// Backups made by hand are never removed or overwritten.
	for i := 2; ; i++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
		path = filepath.Join(dir, base+"-"+strconv.Itoa(i)+".db")
	}
	if err := c.st.Backup(context.Background(), path); err != nil {
		return err
	}
	if c.format == "json" {
		return writeJSON(c.stdout, map[string]any{"file": path})
	}
	fmt.Fprintln(c.stdout, path)
	return nil
}

const (
	backupDir  = "backups"
	dailyKeep  = 14 // daily copies kept
	dailyStamp = "20060102"
)

var dailyName = regexp.MustCompile(`^atask-\d{8}\.db$`)

// dailyBackup copies the database to backups/atask-<yyyyMMdd>.db before the
// first write of the day and keeps the newest dailyKeep copies. A failure is
// a warning: it never stops the write.
func (c *ctx) dailyBackup(now time.Time) {
	if c.shadow != nil {
		return // the write is refused anyway
	}
	dir := filepath.Join(c.ws.Dir, backupDir)
	path := filepath.Join(dir, "atask-"+now.Format(dailyStamp)+".db")
	if _, err := os.Stat(path); err == nil {
		return
	}
	if err := c.copyDaily(dir, path); err != nil {
		fmt.Fprintf(c.stderr, "atask: warning: the daily backup failed (the change is still written): %s\n", err)
	}
}

func (c *ctx) copyDaily(dir, path string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Written under another name first, so a half-written file never has the
	// final name and two processes do not collide.
	tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
	os.Remove(tmp)
	if err := c.st.Backup(context.Background(), tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var daily []string
	for _, e := range entries {
		if dailyName.MatchString(e.Name()) {
			daily = append(daily, e.Name())
		}
	}
	sort.Strings(daily)
	for i := 0; i < len(daily)-dailyKeep; i++ {
		if err := os.Remove(filepath.Join(dir, daily[i])); err != nil {
			return err
		}
	}
	return nil
}

// --- helpers ---

func usage(cmd, msg string) error {
	return errs.New(errs.Usage, "run `atask "+cmd+" -h` for usage", "%s", msg)
}

func parseID(s string) (int64, error) {
	id, ok := item.ParseRef(s)
	if !ok {
		return 0, errs.New(errs.Usage, "write an item number as atask-12 or 12 (add and post print the number, ls shows atask-12)", "invalid number %q", s)
	}
	return id, nil
}

func (c *ctx) printID(id int64) error {
	if c.format == "json" {
		return writeJSON(c.stdout, map[string]int64{"id": id})
	}
	fmt.Fprintln(c.stdout, id)
	return nil
}

// readBody reads a description or comment from a file ("-": stdin).
func (c *ctx) readBody(path string) (string, error) {
	var b []byte
	var err error
	if path == "-" {
		b, err = io.ReadAll(c.stdin)
	} else {
		if !filepath.IsAbs(path) {
			path = filepath.Join(c.cwd, path)
		}
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return "", errs.New(errs.Usage, "check the --body-file path", "read body: %s", err)
	}
	return strings.TrimRight(string(b), "\n"), nil
}

// bodyOf returns the text given by -b or --body-file (not both).
func (c *ctx) bodyOf(cmd string, body, bodyFile *string) (string, error) {
	if *body != "" && *bodyFile != "" {
		return "", usage(cmd, "use either -b or --body-file, not both")
	}
	if *bodyFile != "" {
		return c.readBody(*bodyFile)
	}
	return *body, nil
}

func validSince(s string) bool {
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02T15:04:05-07:00"} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
