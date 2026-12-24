package main

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/circuit/testkit"
)

// During a blue/green deploy the old and the new container run for a while
// against one database file. This test starts the built app twice on one
// data directory and checks what a deploy relies on: both processes become
// ready, a request saved through one is read through the other, one process
// alone holds the snapshot lease, and both stop cleanly.
func TestTwoInstancesShareOneDataDirectory(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and starts the app")
	}
	envSigner := testkit.SignedIdentity(t, "requests")
	dir := t.TempDir()
	bin := filepath.Join(dir, "server")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	data := filepath.Join(dir, "data")
	blue, blueURL := startInstance(t, bin, data)
	waitReady(t, blueURL) // blue migrates first, as the old container has
	green, greenURL := startInstance(t, bin, data)
	waitReady(t, greenURL)

	addRequest(t, envSigner, person, blueURL, "Saved through blue")
	addRequest(t, envSigner, person, greenURL, "Saved through green")
	for _, base := range []string{blueURL, greenURL} {
		page := get(t, envSigner, person, base+"/requests", http.StatusOK)
		for _, want := range []string{"Saved through blue", "Saved through green"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s/requests does not show %q", base, want)
			}
		}
	}

	// Both are active now that traffic has reached them, and only one may
	// hold the snapshot lease.
	db, err := sqlitex.Open(filepath.Join(data, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	holder := ""
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := db.QueryRow(`SELECT holder FROM kit_leases WHERE name = 'snapshot' AND expires_at > ?`, time.Now().UnixMilli()).Scan(&holder)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nobody took the snapshot lease: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	for range 10 {
		var now string
		if err := db.QueryRow(`SELECT holder FROM kit_leases WHERE name = 'snapshot'`).Scan(&now); err != nil {
			t.Fatal(err)
		}
		if now != holder {
			t.Fatalf("the snapshot lease moved from %s to %s while both were running", holder, now)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(data, "snapshot", "app.db")); err != nil {
		t.Errorf("the lease holder wrote no snapshot: %v", err)
	}

	for name, cmd := range map[string]*exec.Cmd{"blue": blue, "green": green} {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Errorf("%s did not stop cleanly: %v", name, err)
		}
	}
}

// An organisation with several campuses runs one copy of the app for each,
// with its own data directory. This test starts two copies of the built app
// on two directories, with one signing key so that an assertion is valid at
// both, and checks that nothing saved at one campus is listed, opened or
// held at the other, and that each copy keeps its own snapshot lease and
// snapshot.
func TestTwoCampusCopiesShareNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and starts the app")
	}
	signer := testkit.SignedIdentity(t, "requests")
	dir := t.TempDir()
	bin := filepath.Join(dir, "server")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	type campus struct {
		name, data, base, title, path string
		cmd                           *exec.Cmd
	}
	campuses := []*campus{{name: "north", title: "North campus trolley"}, {name: "south", title: "South campus trolley"}}
	for _, c := range campuses {
		c.data = filepath.Join(dir, c.name)
		c.cmd, c.base = startInstance(t, bin, c.data)
		waitReady(t, c.base)
	}
	for _, c := range campuses {
		c.path = addRequest(t, signer, person, c.base, c.title)
	}
	for i, c := range campuses {
		other := campuses[1-i]
		for _, who := range []testkit.Identity{person, admin} {
			list := "/requests"
			if who.Email == admin.Email {
				list = "/admin"
			}
			page := get(t, signer, who, c.base+list, http.StatusOK)
			if !strings.Contains(page, c.title) {
				t.Errorf("%s%s does not show its own request to %s", c.name, list, who.Email)
			}
			if strings.Contains(page, other.title) {
				t.Errorf("%s%s shows %s's request to %s", c.name, list, other.name, who.Email)
			}
			if page := get(t, signer, who, c.base+other.path, http.StatusNotFound); strings.Contains(page, other.title) {
				t.Errorf("%s answered %s's request path with its title", c.name, other.name)
			}
		}
	}

	for _, c := range campuses {
		db, err := sqlitex.Open(filepath.Join(c.data, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		rows, err := db.Query(`SELECT title FROM requests`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var title string
			if err := rows.Scan(&title); err != nil {
				t.Fatal(err)
			}
			titles = append(titles, title)
		}
		rows.Close()
		if len(titles) != 1 || titles[0] != c.title {
			t.Errorf("%s's database holds %q, want only %q", c.name, titles, c.title)
		}
		deadline := time.Now().Add(10 * time.Second)
		for {
			var holder string
			err := db.QueryRow(`SELECT holder FROM kit_leases WHERE name = 'snapshot' AND expires_at > ?`, time.Now().UnixMilli()).Scan(&holder)
			if err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s's copy took no snapshot lease of its own: %v", c.name, err)
			}
			time.Sleep(50 * time.Millisecond)
		}
		db.Close()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(c.data, "snapshot", "app.db")); err == nil {
				break
			} else if time.Now().After(deadline) {
				t.Errorf("%s's copy wrote no snapshot in its own directory: %v", c.name, err)
				break
			}
		}
	}

	for _, c := range campuses {
		if err := c.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := c.cmd.Wait(); err != nil {
			t.Errorf("%s did not stop cleanly: %v", c.name, err)
		}
	}
}

// startInstance runs the app on a free port with its database in data.
func startInstance(t *testing.T, bin, data string) (*exec.Cmd, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	base := "http://" + addr
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"LISTEN_ADDR="+addr, "PUBLIC_URL="+base,
		"SQLITE_PATH="+filepath.Join(data, "app.db"),
		"SNAPSHOT_PATH="+filepath.Join(data, "snapshot", "app.db"),
		"EMAIL_BACKEND=off", "MAIL_TRANSPORT=", "TIME_ZONE=Australia/Melbourne",
		// The test's requests come from loopback, which stands for the proxy.
		"BACKBAR_PROXY_ADDRESS=127.0.0.1")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return cmd, base
}

func waitReady(t *testing.T, base string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		res, err := http.Get(base + "/readyz")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not become ready: %v", base, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

var (
	person = testkit.Identity{Email: "person@example.org", Roles: []string{"user"}}
	admin  = testkit.Identity{Email: "admin@example.org", Roles: []string{"user", "admin"}}
)

// identify sends the person's identity headers with the gateway's signed
// assertion of them.
func identify(r *http.Request, signer *testkit.Signer, who testkit.Identity) {
	who.Sign(r)
	signer.Sign(r)
}

// addRequest saves a request as who and returns its path.
func addRequest(t *testing.T, signer *testkit.Signer, who testkit.Identity, base, title string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/requests", strings.NewReader(url.Values{"title": {title}, "body": {"Maintenance example"}, "category": {"maintenance"}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	identify(req, signer, who)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", base)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("saving a request through %s: %d %s", base, res.StatusCode, b)
	}
	path, _, _ := strings.Cut(res.Header.Get("Location"), "?")
	if !strings.HasPrefix(path, "/requests/") {
		t.Fatalf("saving a request through %s answered Location %q", base, res.Header.Get("Location"))
	}
	return path
}

func get(t *testing.T, signer *testkit.Signer, who testkit.Identity, u string, want int) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	identify(req, signer, who)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		t.Fatalf("GET %s: %d, want %d", u, res.StatusCode, want)
	}
	return string(b)
}
