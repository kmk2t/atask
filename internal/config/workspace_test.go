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

func TestFindWithoutHome(t *testing.T) {
	if _, err := Find(FindInput{Env: map[string]string{}, Cwd: t.TempDir()}); err != ErrNoHome {
		t.Fatalf("err = %v, want ErrNoHome", err)
	}
}
