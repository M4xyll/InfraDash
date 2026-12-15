package inventory

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

// TestConcurrentHierarchyWrites hammers one subtree with creations, edits,
// re-parenting and server location changes at the same time. Every
// operation must succeed (no deadlock, no lock error) and every descendant
// must end up carrying its root server's location.
func TestConcurrentHierarchyWrites(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	paris, lyon := h.createLocation("Paris"), h.createLocation("Lyon")
	srvA := h.createAsset(map[string]any{"kind": "server", "name": "a", "location_id": paris.ID})
	srvB := h.createAsset(map[string]any{"kind": "server", "name": "b", "location_id": lyon.ID})
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srvA.ID})

	const rounds = 20
	var wg sync.WaitGroup
	errs := make(chan error, 256)
	run := func(n int, fn func(i int) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range n {
				if err := fn(i); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	str := func(s string) *string { return &s }

	run(rounds, func(i int) error { // server A moves back and forth
		loc := paris.ID
		if i%2 == 0 {
			loc = lyon.ID
		}
		_, err := h.mod.updateAsset(ctx, srvA.ID, &updateAssetRequest{LocationID: nullable[string]{Set: true, Value: &loc}})
		return err
	})
	run(rounds, func(i int) error { // VMs appear under A
		_, err := h.mod.createAsset(ctx, &createAssetRequest{Kind: kindVM, Name: fmt.Sprintf("vm-%d", i), ParentID: &srvA.ID})
		return err
	})
	run(rounds, func(i int) error { // containers appear under the VM
		_, err := h.mod.createAsset(ctx, &createAssetRequest{Kind: kindContainer, Name: fmt.Sprintf("ct-%d", i), ParentID: &vm.ID})
		return err
	})
	run(rounds, func(i int) error { // the VM hops between servers
		parent := srvA.ID
		if i%2 == 0 {
			parent = srvB.ID
		}
		_, err := h.mod.updateAsset(ctx, vm.ID, &updateAssetRequest{ParentID: nullable[string]{Set: true, Value: &parent}})
		return err
	})
	run(rounds, func(i int) error { // short-lived containers come and go
		d, err := h.mod.createAsset(ctx, &createAssetRequest{Kind: kindContainer, Name: fmt.Sprintf("tmp-%d", i), ParentID: &vm.ID})
		if err != nil {
			return err
		}
		return h.mod.deleteAsset(ctx, d.ID)
	})
	run(rounds, func(i int) error { // the VM is renamed
		_, err := h.mod.updateAsset(ctx, vm.ID, &updateAssetRequest{Name: str(fmt.Sprintf("vm-renamed-%d", i))})
		return err
	})
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent write failed: %v", err)
	}

	var bad int
	h.scalar(&bad, `
		SELECT count(*) FROM assets c
		  JOIN assets p ON p.id = c.parent_id
		  LEFT JOIN assets g ON g.id = p.parent_id
		 WHERE c.location_id IS DISTINCT FROM (CASE WHEN g.id IS NULL THEN p.location_id ELSE g.location_id END)`)
	if bad != 0 {
		t.Fatalf("%d assets do not carry their root server's location", bad)
	}
}
