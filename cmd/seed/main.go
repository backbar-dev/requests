//go:build perf && (kitseed || kittest)

// Command seed prepares a verified benchmark app.db.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/seed"
	"github.com/backbar-dev/circuit/sqlitex"

	"github.com/backbar-dev/requests/internal/store"
)

// schema names the sidecar's format.
const schema = "backbar.dataset/1"

// bodyWords is the number of words in each seeded request.
const bodyWords = 12

// verifySample is the number of bulk requests read back through the store.
const verifySample = 50

// sidecar is <size>-<seed>.json.
type sidecar struct {
	Schema     string `json:"schema"`
	Name       string `json:"name"`
	Size       int    `json:"size"`
	Seed       uint64 `json:"seed"`
	Method     string `json:"method"`
	Checksum   string `json:"checksum"`
	Migrations string `json:"migrations"`
}

func main() {
	size := flag.String("size", "", "the dataset size: 100, 10k, 100k, 1m or a number of requests")
	seedN := flag.Uint64("seed", 1, "the plan's seed")
	dir := flag.String("dir", "perf/data", "where the dataset is kept")
	facts := flag.String("facts", "", "a make perf facts file to append the dataset's facts to")
	dest := flag.String("install", "", "new run directory for app.db")
	flag.Parse()
	os.Setenv("GATEWAY_ASSERTION", "enforce")
	if err := run(context.Background(), *size, *seedN, *dir, *facts, *dest); err != nil {
		fmt.Fprintln(os.Stderr, "make seed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, size string, seedN uint64, dir, factsPath, dest string) error {
	n, err := seed.ParseSize(size)
	if err != nil {
		return err
	}
	name := strings.ToLower(size)
	plan := seed.DefaultPlan(n)
	plan.Seed = seedN
	base := filepath.Join(dir, fmt.Sprintf("%s-%d", name, seedN))
	dbPath, sidePath := base+".db", base+".json"

	migr, err := migrationsHash()
	if err != nil {
		return err
	}
	side, ok := reusable(ctx, dbPath, sidePath, name, plan, migr)
	if ok {
		fmt.Printf("The dataset %s is up to date: %s\n", name, dbPath)
	} else {
		if side, err = build(ctx, dir, dbPath, sidePath, name, plan, migr); err != nil {
			return err
		}
		fmt.Printf("Built the dataset %s (%d requests, %s): %s\n", name, plan.Size, side.Method, dbPath)
	}
	if dest != "" {
		if err := install(ctx, dbPath, dest, plan, side.Checksum); err != nil {
			return err
		}
	}
	if factsPath != "" {
		f, err := os.OpenFile(factsPath, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			return err
		}
		fmt.Fprintf(f, "dataset=%s\ndataset_size=%d\ndataset_seed=%d\ndataset_method=%s\ndataset_checksum=%s\n",
			side.Name, side.Size, side.Seed, side.Method, side.Checksum)
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// migrationsHash is a hash of the app's migration files in name order, so a
// dataset built before a migration changed is rebuilt.
func migrationsHash() (string, error) {
	fsys := store.Migrations()
	var names []string
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	h := sha256.New()
	var l [8]byte
	for _, p := range names {
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return "", err
		}
		for _, part := range [][]byte{[]byte(p), b} {
			binary.BigEndian.PutUint64(l[:], uint64(len(part)))
			h.Write(l[:])
			h.Write(part)
		}
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// reusable reports whether the cached dataset matches the plan, the
// migrations and its own sidecar. The check reads a copy, so the cache is
// never touched.
func reusable(ctx context.Context, dbPath, sidePath, name string, plan seed.Plan, migr string) (sidecar, bool) {
	var s sidecar
	b, err := os.ReadFile(sidePath)
	if err != nil || json.Unmarshal(b, &s) != nil {
		return s, false
	}
	if s.Schema != schema || s.Name != name || s.Size != plan.Size || s.Seed != plan.Seed || s.Migrations != migr || s.Method != method(plan) {
		return s, false
	}
	tmp, err := os.MkdirTemp("", "seed-check-")
	if err != nil {
		return s, false
	}
	defer os.RemoveAll(tmp)
	cp := filepath.Join(tmp, "check.db")
	if err := copyFile(dbPath, cp); err != nil {
		return s, false
	}
	sum, err := checksum(ctx, cp)
	return s, err == nil && sum == s.Checksum
}

func method(p seed.Plan) string {
	if p.Size <= seed.StoreLimit {
		return "store"
	}
	return "bulk"
}

// build makes the dataset in a temporary file beside the cache and moves it
// into place, then writes the sidecar.
func build(ctx context.Context, dir, dbPath, sidePath, name string, plan seed.Plan, migr string) (sidecar, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return sidecar{}, err
	}
	_ = os.Remove(sidePath)
	tmp, err := os.MkdirTemp(dir, ".build-")
	if err != nil {
		return sidecar{}, err
	}
	defer os.RemoveAll(tmp)
	work := filepath.Join(tmp, "app.db")
	st, err := store.Open(ctx, work)
	if err != nil {
		return sidecar{}, err
	}
	if err = st.Close(); err != nil {
		return sidecar{}, err
	}
	m := method(plan)
	switch m {
	case "store":
		err = viaStore(ctx, filepath.Join(tmp, "app.db"), plan)
	default:
		err = bulk(ctx, work, plan)
	}
	if err != nil {
		return sidecar{}, err
	}
	if err = verify(ctx, tmp, plan); err != nil {
		return sidecar{}, err
	}
	sum, err := checksum(ctx, work)
	if err != nil {
		return sidecar{}, err
	}
	for _, ext := range []string{"-wal", "-shm"} {
		_ = os.Remove(work + ext)
		_ = os.Remove(dbPath + ext)
	}
	if err := os.Rename(work, dbPath); err != nil {
		return sidecar{}, err
	}
	s := sidecar{Schema: schema, Name: name, Size: plan.Size, Seed: plan.Seed, Method: m, Checksum: sum, Migrations: migr}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return sidecar{}, err
	}
	if err := os.WriteFile(sidePath+".tmp", append(b, '\n'), 0o644); err != nil {
		return sidecar{}, err
	}
	if err := os.Rename(sidePath+".tmp", sidePath); err != nil {
		return sidecar{}, err
	}
	// The cache must pass the same check a later run makes, or it is not
	// complete (for example, a WAL that was not checkpointed into the file).
	if _, ok := reusable(ctx, dbPath, sidePath, name, plan, migr); !ok {
		_ = os.Remove(sidePath)
		return sidecar{}, errors.New("the dataset does not match its own checksum after it was built")
	}
	return s, nil
}

func as(ctx context.Context, email string) context.Context {
	return seed.As(ctx, gateway.Identity{Email: email, Roles: []string{"user"}})
}

const (
	member   = "Fictional member"
	title    = "Trolley maintenance"
	category = "maintenance"
)

func install(ctx context.Context, cache, dest string, plan seed.Plan, want string) error {
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("seed destination already exists: %s", dest)
	} else if !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	path := filepath.Join(tmp, "app.db")
	if err = copyFile(cache, path); err != nil {
		return err
	}
	if err = verify(ctx, tmp, plan); err != nil {
		return err
	}
	got, err := checksum(ctx, path)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("database checksum changed during installation")
	}
	return os.Rename(tmp, dest)
}

func viaStore(ctx context.Context, path string, plan seed.Plan) error {
	st, err := store.Open(ctx, path)
	if err != nil {
		return err
	}
	var at time.Time
	st.WithClock(func() time.Time { return at })
	err = seed.ViaStore(ctx, plan, func(ctx context.Context, i int) error {
		pctx := as(ctx, plan.Owner(i))
		g, err := st.Records().Create(pctx, store.Requests)
		if err != nil {
			return err
		}
		at = plan.Time(i)
		_, err = st.AddRequest(pctx, g, member, store.Submission{Title: title, Category: category, Body: plan.Text(i, bodyWords)})
		return err
	})
	if err = errors.Join(err, st.Close()); err != nil {
		return err
	}
	// Only this fresh, unreferenced fictional dataset uses stable IDs. The
	// ordinary store generated random IDs, which would change every checksum.
	db, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE requests SET id = printf('%026d', rowid)")
	return errors.Join(err, db.Close())
}

func requestID(i int) string { return fmt.Sprintf("%026d", i+1) }

func bulk(ctx context.Context, path string, plan seed.Plan) error {
	db, err := sqlitex.Open(path)
	if err != nil {
		return err
	}
	cols := []string{"id", "author_email", "author_name", "title", "body", "category", "resource", "created_at", "updated_at"}
	err = seed.Bulk(ctx, db, plan, store.Requests, cols, func(i int) []any {
		stamp := plan.Time(i).UTC().Format("2006-01-02T15:04:05.000000000Z")
		return []any{requestID(i), plan.Owner(i), member, title, plan.Text(i, bodyWords), category, "", stamp, stamp}
	})
	return errors.Join(err, db.Close())
}

func verify(ctx context.Context, root string, plan seed.Plan) error {
	st, err := store.Open(ctx, filepath.Join(root, "app.db"))
	if err != nil {
		return err
	}
	err = seed.Verify(ctx, plan, verifySample, func(ctx context.Context, i int) error {
		pctx := as(ctx, plan.Owner(i))
		g, err := st.Records().Check(pctx, store.Requests, requestID(i), ownership.Read)
		if err != nil {
			return err
		}
		r, err := st.Request(pctx, g)
		if err != nil {
			return err
		}
		if r.ID != requestID(i) || r.AuthorEmail != plan.Owner(i) || r.Body != plan.Text(i, bodyWords) || !r.Created.Equal(plan.Time(i)) || r.Status != store.Submitted {
			return fmt.Errorf("request %d did not read back as seeded", i+1)
		}
		return nil
	})
	return errors.Join(err, st.Close())
}

func checksum(ctx context.Context, path string) (string, error) {
	db, err := sqlitex.Open(path)
	if err != nil {
		return "", err
	}
	sum, err := seed.Checksum(ctx, db, store.Requests)
	return sum, errors.Join(err, db.Close())
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
