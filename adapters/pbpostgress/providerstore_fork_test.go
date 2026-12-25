package pbpostgress

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	pocketbase "github.com/compdani/pb-postgress"

	"github.com/compdani/pocketbase-mcp/chat/provider/catalog"
	"github.com/compdani/pocketbase-mcp/chat/provider/codex"
)

// Write transactions run in parallel (pb-postgress v0.42.0), so first writes
// of the same row race on its unique index. Every one must still succeed.
func TestProviderStoreConcurrentFirstWrites(t *testing.T) {
	dsn := os.Getenv("PB_DB_DSN")
	if dsn == "" {
		t.Skip("needs PB_DB_DSN (disposable Postgres)")
	}
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), DefaultEncryptionEnv: "PB_TEST_ENCRYPTION_KEY", DBDriver: "postgres", DBDSN: dsn})
	// Set only after Bootstrap, which would encrypt the settings row that all
	// tests share.
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.ResetBootstrapState() })
	t.Setenv("PB_TEST_ENCRYPTION_KEY", strings.Repeat("k", 32))
	scope := catalog.Scope{Namespace: "race", Mount: "/mcp"}
	store, err := NewProviderStore(app, ProviderStoreOptions{Prefix: chatTestPrefix(t), Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	race := func(write func(n int) error) {
		t.Helper()
		var wg sync.WaitGroup
		errs := make([]error, 8)
		start := make(chan struct{})
		for i := range errs {
			wg.Go(func() {
				<-start
				errs[i] = write(i)
			})
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Errorf("concurrent write: %v", err)
			}
		}
	}
	for round := range 10 {
		key := fmt.Sprintf("setting%d", round)
		race(func(n int) error { return store.SaveSetting(ctx, scope, key, n) })
		var got int
		if err := store.LoadSetting(ctx, scope, key, &got); err != nil {
			t.Fatal(err)
		}

		id := fmt.Sprintf("codex%d", round)
		race(func(n int) error {
			return store.SaveCredentials(ctx, scope, id, &codex.Credentials{AccessToken: fmt.Sprint(n)})
		})
		if _, err := store.LoadCredentials(ctx, scope, id); err != nil {
			t.Fatal(err)
		}
	}
}
