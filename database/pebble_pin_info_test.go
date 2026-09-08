package database

import (
	"testing"

	"meta-file-system/model"
)

// CreateOrUpdatePinInfo must back-fill a real block height over a mempool-first
// record (height 0 with a later wall-clock timestamp), and must not downgrade
// an already-confirmed height when an older block is re-scanned.
func TestPebbleCreateOrUpdatePinInfoHeightBackfill(t *testing.T) {
	dbi := newTestPebble(t)

	pinID := "pininfo-backfill-1i0"

	// ZMQ mempool-first ingest: height 0, wall-clock timestamp.
	if err := dbi.CreateOrUpdatePinInfo(&model.IndexerPinInfo{
		PinID:     pinID,
		Path:      "/file/index",
		Operation: "create",
		Timestamp: 2000,
	}); err != nil {
		t.Fatalf("create mempool pin info: %v", err)
	}

	// Block scan re-reaches the tx: older timestamp, real height.
	if err := dbi.CreateOrUpdatePinInfo(&model.IndexerPinInfo{
		PinID:       pinID,
		Path:        "/file/index",
		Operation:   "create",
		BlockHeight: 880123,
		Timestamp:   1000,
	}); err != nil {
		t.Fatalf("update with block height: %v", err)
	}
	got, err := dbi.GetPinInfoByPinID(pinID)
	if err != nil {
		t.Fatalf("get pin info: %v", err)
	}
	if got.BlockHeight != 880123 {
		t.Errorf("BlockHeight = %d, want 880123 (back-fill over mempool record)", got.BlockHeight)
	}

	// An older-block re-scan must not downgrade a confirmed height.
	if err := dbi.CreateOrUpdatePinInfo(&model.IndexerPinInfo{
		PinID:       pinID,
		Path:        "/file/index",
		Operation:   "create",
		BlockHeight: 880000,
		Timestamp:   900,
	}); err != nil {
		t.Fatalf("re-scan older block: %v", err)
	}
	got, err = dbi.GetPinInfoByPinID(pinID)
	if err != nil {
		t.Fatalf("get pin info after re-scan: %v", err)
	}
	if got.BlockHeight != 880123 {
		t.Errorf("BlockHeight = %d, want 880123 (no downgrade)", got.BlockHeight)
	}
}
