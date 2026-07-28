package orchsync

import (
	"context"
	"errors"
	"testing"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/role"
)

// TestStatusDistinguishesInstalledFromSyncedVersion reproduces the
// SecureLens ORCH-version regression: the integration was synchronized
// against ORCH 1.0.31, and the binary currently on the host has since been
// upgraded to 1.0.32. Status must report both, never silently substituting
// one for the other.
func TestStatusDistinguishesInstalledFromSyncedVersion(t *testing.T) {
	root, service, adapter := initialized(t, role.KeyBackend)
	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	// Sync recorded the version synced against.
	synced, err := service.Status(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if synced.OrchVersion != "1.0.31" {
		t.Fatalf("precondition: synced version = %q, want 1.0.31 (the fake adapter's default)", synced.OrchVersion)
	}

	// The host's ORCH is then upgraded, independent of anything Foundry did.
	adapter.capabilities.Version = "1.0.32"

	// A fresh Service simulates the next "foundry status" invocation — a
	// real CLI run never reuses a Service across processes, so this is what
	// actually happens after a host-side upgrade; a Service.Capabilities
	// cache within one instance is a same-process optimisation, not a
	// promise the version can never change underneath it.
	fresh := NewService(root, Options{Clock: clock.Fixed(testTime), Adapter: adapter})
	refreshed, err := fresh.Status(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.OrchVersion != "1.0.31" {
		t.Errorf("OrchVersion = %q, want it to remain 1.0.31 — a status read must not silently update what was last synchronized", refreshed.OrchVersion)
	}
	if refreshed.InstalledVersion != "1.0.32" {
		t.Errorf("InstalledVersion = %q, want the freshly detected 1.0.32", refreshed.InstalledVersion)
	}
}

// TestStatusWithoutRefreshLeavesInstalledVersionUnset confirms that a plain
// (non-refresh) status read reports the stored synchronized version
// accurately, and does not fabricate an installed-version claim it never
// checked for.
func TestStatusWithoutRefreshLeavesInstalledVersionUnset(t *testing.T) {
	_, service, _ := initialized(t, role.KeyBackend)
	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	summary, err := service.Status(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.OrchVersion != "1.0.31" {
		t.Errorf("OrchVersion = %q, want 1.0.31", summary.OrchVersion)
	}
	if summary.InstalledVersion != "" {
		t.Errorf("InstalledVersion = %q, want empty: no refresh was requested, so none was detected", summary.InstalledVersion)
	}
}

// TestStatusRefreshWithOrchUnavailableKeepsSyncedVersion confirms that when
// a live ORCH probe fails (binary missing, host unreachable), the stored
// synchronized version is still reported accurately rather than being lost
// or replaced with a zero value.
func TestStatusRefreshWithOrchUnavailableKeepsSyncedVersion(t *testing.T) {
	root, service, adapter := initialized(t, role.KeyBackend)
	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	// Before refreshing, confirm the stored version.
	before, err := service.Status(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if before.OrchVersion != "1.0.31" {
		t.Fatalf("precondition: OrchVersion = %q, want 1.0.31", before.OrchVersion)
	}

	// ORCH becomes unreachable (uninstalled, host down, whatever the cause).
	adapter.inspectErr = errors.New("orch: not found")

	// A fresh Service, for the same reason as above: Capabilities is cached
	// per-instance, and a real second CLI invocation would not share that
	// cache.
	fresh := NewService(root, Options{Clock: clock.Fixed(testTime), Adapter: adapter})
	degraded, err := fresh.Status(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if degraded.OrchVersion != "1.0.31" {
		t.Errorf("OrchVersion = %q, want the stored synchronized version to survive a failed live probe", degraded.OrchVersion)
	}
	if degraded.InstalledVersion != "" {
		t.Errorf("InstalledVersion = %q, want empty when detection failed", degraded.InstalledVersion)
	}
	if degraded.Status != StatusDegraded {
		t.Errorf("Status = %q, want degraded", degraded.Status)
	}
}
