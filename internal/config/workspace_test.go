package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindOrder(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "homedir")
	proj := filepath.Join(root, "proj")
	deep := filepath.Join(proj, "a", "b")
	if err := os.MkdirAll(filepath.Join(proj, DirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	flagDB := filepath.Join(root, "flag.db")
	envDB := filepath.Join(root, "env.db")

	cases := []struct {
		name   string
		in     FindInput
		wantDB string
		src    Source
	}{
		{"flag wins", FindInput{Flag: flagDB, Env: map[string]string{"ATASK_DB": envDB}, Cwd: deep, HomeDir: home}, flagDB, SourceFlag},
		{"env next", FindInput{Env: map[string]string{"ATASK_DB": envDB}, Cwd: deep, HomeDir: home}, envDB, SourceEnv},
		{"search upwards", FindInput{Env: map[string]string{}, Cwd: deep, HomeDir: home}, filepath.Join(proj, DirName, DBName), SourceSearch},
		{"xdg", FindInput{Env: map[string]string{"XDG_DATA_HOME": filepath.Join(root, "xdg")}, Cwd: other, HomeDir: home},
			filepath.Join(root, "xdg", "atask", DBName), SourceXDG},
		{"home fallback", FindInput{Env: map[string]string{}, Cwd: other, HomeDir: home},
			filepath.Join(home, ".local", "share", "atask", DBName), SourceXDG},
		{"flag is a directory", FindInput{Flag: filepath.Join(proj, DirName), Cwd: other}, filepath.Join(proj, DirName, DBName), SourceFlag},
		{"relative flag", FindInput{Flag: "x.db", Cwd: other}, filepath.Join(other, "x.db"), SourceFlag},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws, err := Find(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if ws.DB != c.wantDB || ws.Source != c.src {
				t.Fatalf("got %s (%s), want %s (%s)", ws.DB, ws.Source, c.wantDB, c.src)
			}
			if ws.Config != filepath.Join(filepath.Dir(ws.DB), FileName) {
				t.Fatalf("config = %s", ws.Config)
			}
		})
	}
}

func TestShadowed(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real", DirName)
	demo := filepath.Join(root, "demo")
	nested := filepath.Join(root, "real", "work", "demo")
	tmp := filepath.Join(root, "tmp", DirName)
	for _, d := range []string{real, filepath.Join(real, "..", "sub"), filepath.Join(demo, DirName), filepath.Join(root, "plain"),
		filepath.Join(nested, DirName), filepath.Join(nested, "sub"), tmp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(root, "real"), link); err != nil {
		t.Fatal(err)
	}
	// A base clone outside the real tree finds the real workspace through a
	// linked .atask.
	base := filepath.Join(root, "base", "repo")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(root, "base", DirName)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		in      FindInput
		shadows string // the workspace dir reported, or "" for none
	}{
		{"env and a fresh workspace in the cwd", FindInput{Env: map[string]string{"ATASK_DB": real}, Cwd: demo}, filepath.Join(demo, DirName)},
		{"env as a file", FindInput{Env: map[string]string{"ATASK_DB": filepath.Join(real, DBName)}, Cwd: demo}, filepath.Join(demo, DirName)},
		{"env is the workspace of the cwd", FindInput{Env: map[string]string{"ATASK_DB": real}, Cwd: filepath.Join(root, "real", "sub")}, ""},
		{"env as a file in the workspace of the cwd", FindInput{Env: map[string]string{"ATASK_DB": filepath.Join(real, DBName)}, Cwd: filepath.Join(root, "real")}, ""},
		{"env through a symlink", FindInput{Env: map[string]string{"ATASK_DB": filepath.Join(link, DirName)}, Cwd: filepath.Join(root, "real", "sub")}, ""},
		{"below a workspace inside the tree of env", FindInput{Env: map[string]string{"ATASK_DB": real}, Cwd: filepath.Join(nested, "sub")}, filepath.Join(nested, DirName)},
		{"a temporary env below the real workspace", FindInput{Env: map[string]string{"ATASK_DB": tmp}, Cwd: filepath.Join(root, "real", "sub")}, ""},
		{"a linked .atask of env", FindInput{Env: map[string]string{"ATASK_DB": real}, Cwd: base}, ""},
		{"no workspace in the cwd", FindInput{Env: map[string]string{"ATASK_DB": real}, Cwd: filepath.Join(root, "plain")}, ""},
		{"--db is never shadowed", FindInput{Flag: real, Cwd: demo}, ""},
		{"search is never shadowed", FindInput{Env: map[string]string{}, Cwd: demo}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws, err := Find(c.in)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := Shadowed(ws, c.in.Cwd)
			if c.shadows == "" {
				if ok {
					t.Fatalf("shadowed by %s, want none", got.Dir)
				}
				return
			}
			if !ok || got.Dir != c.shadows {
				t.Fatalf("got %q (%v), want %s", got.Dir, ok, c.shadows)
			}
		})
	}
}

func TestFindWithoutHome(t *testing.T) {
	if _, err := Find(FindInput{Env: map[string]string{}, Cwd: t.TempDir()}); err != ErrNoHome {
		t.Fatalf("err = %v, want ErrNoHome", err)
	}
}
