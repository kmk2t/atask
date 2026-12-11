package config

import (
	"errors"
	"os"
	"path/filepath"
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
	if in.Cwd != "" {
		dir := in.Cwd
		for {
			cand := filepath.Join(dir, DirName)
			if st, err := os.Stat(cand); err == nil && st.IsDir() {
				return inDir(cand, SourceSearch), nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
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
