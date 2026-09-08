package indexer_service

import (
	"testing"
	"time"

	"meta-file-system/database"
	"meta-file-system/indexer"
	"meta-file-system/model"
)

// A pin ingested from the mempool via ZMQ lands with height 0 and a
// wall-clock timestamp. When the block scan later re-reaches the tx, the
// "already indexed" branches used to skip it, leaving block_height at 0
// forever. These tests prove the index/chunk branches now back-fill the
// confirmed height, mirroring the file PIN branch.

func TestHandleTransaction_IndexPinBackfillsBlockHeight(t *testing.T) {
	s, _ := newMergeTestService(t)

	const pinID = "idxpin-backfill-1i0"
	const confirmedHeight = int64(880123)

	// Seed the state a ZMQ-first ingestion leaves behind: merged file + pin
	// info, both at height 0 with a wall-clock timestamp.
	if err := s.indexerFileDAO.Create(&model.IndexerFile{
		PinID:       pinID,
		FirstPinID:  pinID,
		Operation:   "create",
		ChainName:   "mvc",
		BlockHeight: 0,
		Timestamp:   time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("seed indexer file: %v", err)
	}
	if err := database.DB.CreateOrUpdatePinInfo(&model.IndexerPinInfo{
		PinID:       pinID,
		FirstPinID:  pinID,
		FirstPath:   "/file/index",
		Path:        "/file/index",
		Operation:   "create",
		ContentType: "metafile/index",
		ChainName:   "mvc",
		BlockHeight: 0,
		Timestamp:   time.Now().UnixMilli(),
	}); err != nil {
		t.Fatalf("seed pin info: %v", err)
	}

	// Block scan re-reaches the tx with its real (older) block timestamp.
	metaDataTx := &indexer.MetaIDDataTx{
		TxID:      "tx-" + pinID,
		ChainName: "mvc",
		MetaIDData: []*indexer.MetaIDData{{
			PinID:       pinID,
			Path:        "/file/index",
			Operation:   "create",
			ContentType: "metafile/index",
			ChainName:   "mvc",
		}},
	}
	blockTime := time.Now().Add(-time.Hour).UnixMilli()
	if err := s.handleTransaction(nil, metaDataTx, confirmedHeight, blockTime); err != nil {
		t.Fatalf("handleTransaction: %v", err)
	}

	file, err := s.indexerFileDAO.GetByPinID(pinID)
	if err != nil || file == nil {
		t.Fatalf("get indexer file: %v", err)
	}
	if file.BlockHeight != confirmedHeight {
		t.Errorf("IndexerFile.BlockHeight = %d, want %d", file.BlockHeight, confirmedHeight)
	}

	pinInfo, err := database.DB.GetPinInfoByPinID(pinID)
	if err != nil || pinInfo == nil {
		t.Fatalf("get pin info: %v", err)
	}
	if pinInfo.BlockHeight != confirmedHeight {
		t.Errorf("IndexerPinInfo.BlockHeight = %d, want %d", pinInfo.BlockHeight, confirmedHeight)
	}
}

func TestHandleTransaction_ChunkPinBackfillsBlockHeight(t *testing.T) {
	s, _ := newMergeTestService(t)

	const pinID = "chunkpin-backfill-1i0"
	const confirmedHeight = int64(880124)

	if err := s.indexerFileChunkDAO.Create(&model.IndexerFileChunk{
		PinID:       pinID,
		Path:        "/file/chunk/" + pinID,
		Operation:   "create",
		ContentType: "metafile/chunk",
		ChainName:   "mvc",
		BlockHeight: 0,
	}); err != nil {
		t.Fatalf("seed chunk: %v", err)
	}

	metaDataTx := &indexer.MetaIDDataTx{
		TxID:      "tx-" + pinID,
		ChainName: "mvc",
		MetaIDData: []*indexer.MetaIDData{{
			PinID:       pinID,
			Path:        "/file/chunk/" + pinID,
			Operation:   "create",
			ContentType: "metafile/chunk",
			ChainName:   "mvc",
		}},
	}
	blockTime := time.Now().Add(-time.Hour).UnixMilli()
	if err := s.handleTransaction(nil, metaDataTx, confirmedHeight, blockTime); err != nil {
		t.Fatalf("handleTransaction: %v", err)
	}

	chunk, err := s.indexerFileChunkDAO.GetByPinID(pinID)
	if err != nil || chunk == nil {
		t.Fatalf("get chunk: %v", err)
	}
	if chunk.BlockHeight != confirmedHeight {
		t.Errorf("IndexerFileChunk.BlockHeight = %d, want %d", chunk.BlockHeight, confirmedHeight)
	}
}
