package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// DirName is the workspace directory searched for from the cwd upwards.
const DirName = ".atask"

// DBName is the database file inside a workspace directory.
const DBName = "atask.db"

// Source tells how the workspace was found.
type Source string

const (
	SourceFlag   Source = "flag"   // --db
	SourceEnv    Source = "env"    // ATASK_DB
	SourceSearch Source = "search" // .atask/ in the cwd or a parent
	SourceXDG    Source = "xdg"    // $XDG_DATA_HOME/atask
)

// Workspace is the place where the database and config live.
type Workspace struct {
	Dir    string // directory holding the DB and config.toml
	DB     string // database file
	Config string // config file (may not exist)
	Source Source
}

// FindInput is everything workspace resolution depends on.
// Callers pass values explicitly so tests never read the real environment.
type FindInput struct {
	Flag    string            // value of --db
	Env     map[string]string // environment
	Cwd     string
	HomeDir string
}

// ErrNoHome is returned when no workspace is found and no home or XDG dir is known.
var ErrNoHome = errors.New("cannot locate a workspace: set --db, ATASK_DB, XDG_DATA_HOME or HOME")

// Find resolves the workspace: --db, then ATASK_DB, then .atask/ from the cwd
// upwards, then $XDG_DATA_HOME/atask (default ~/.local/share/atask).
// --db and ATASK_DB accept either a database file or a workspace directory.
func Find(in FindInput) (Workspace, error) {
	if in.Flag != "" {
		return fromPath(in.Flag, in.Cwd, SourceFlag), nil
	}
	if v := in.Env["ATASK_DB"]; v != "" {
		return fromPath(v, in.Cwd, SourceEnv), nil
	}
	if ws, ok := search(in.Cwd); ok {
		return ws, nil
	}
	data := in.Env["XDG_DATA_HOME"]
	if data == "" {
		if in.HomeDir == "" {
			return Workspace{}, ErrNoHome
		}
		data = filepath.Join(in.HomeDir, ".local", "share")
	}
	return inDir(filepath.Join(data, "atask"), SourceXDG), nil
}

// search looks for .atask/ in cwd and its parents.
func search(cwd string) (Workspace, bool) {
	if cwd == "" {
		return Workspace{}, false
	}
	dir := cwd
	for {
		cand := filepath.Join(dir, DirName)
		if st, err := os.Stat(cand); err == nil && st.IsDir() {
			return inDir(cand, SourceSearch), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Workspace{}, false
		}
		dir = parent
	}
}

// Shadowed returns the workspace found from cwd upwards when ATASK_DB chose
// another database and that workspace looks like the one meant: it is in
// cwd itself, or inside the directory that holds ATASK_DB's workspace. That
// is how a test or a sample script that runs `atask init .` in a fresh
// directory, while ATASK_DB still points to the real database, would write
// to the real one. A workspace found further up, outside ATASK_DB's tree
// (a test that set ATASK_DB to a temporary database and runs below the real
// workspace), is not reported.
func Shadowed(ws Workspace, cwd string) (Workspace, bool) {
	if ws.Source != SourceEnv {
		return Workspace{}, false
	}
	found, ok := search(cwd)
	if !ok {
		return Workspace{}, false
	}
	fdb, edb := resolve(found.DB), resolve(ws.DB)
	if fdb == edb {
		return Workspace{}, false
	}
	fdir, edir := filepath.Dir(fdb), filepath.Dir(edb)
	eroot := edir
	if filepath.Base(edir) == DirName {
		eroot = filepath.Dir(edir)
	}
	if filepath.Dir(fdir) == resolveDir(cwd) || within(fdir, eroot) {
		return found, true
	}
	return Workspace{}, false
}

// within reports whether dir is below root.
func within(dir, root string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func resolveDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return filepath.Clean(dir)
}

// resolve resolves symlinks in the directory of p (on macOS /tmp is
// /private/tmp); the file itself need not exist.
func resolve(p string) string {
	dir, base := filepath.Split(filepath.Clean(p))
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	return filepath.Join(dir, base)
}

func fromPath(p, cwd string, src Source) Workspace {
	if !filepath.IsAbs(p) && cwd != "" {
		p = filepath.Join(cwd, p)
	}
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return inDir(p, src)
	}
	dir := filepath.Dir(p)
	return Workspace{Dir: dir, DB: p, Config: filepath.Join(dir, FileName), Source: src}
}

func inDir(dir string, src Source) Workspace {
	return Workspace{Dir: dir, DB: filepath.Join(dir, DBName), Config: filepath.Join(dir, FileName), Source: src}
}
