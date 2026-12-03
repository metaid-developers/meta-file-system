package upload_service

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"meta-file-system/conf"
	"meta-file-system/database"
	"meta-file-system/node"
)

func makeMinimalRawTxHex(version int32) string {
	buf := make([]byte, 10)
	binary.LittleEndian.PutUint32(buf[:4], uint32(version))
	// 0 inputs, 0 outputs, locktime 0 -> valid minimal serialized tx
	return hex.EncodeToString(buf)
}

func setupUploaderGuardTestEnv(t *testing.T, mode string) {
	t.Helper()
	prevCfg := conf.Cfg
	prevRpc := make(map[string]conf.RpcConfig, len(conf.RpcConfigMap))
	for k, v := range conf.RpcConfigMap {
		prevRpc[k] = v
	}
	prevDB := database.UploaderDB

	conf.Cfg = &conf.Config{
		Net: "livenet",
		Uploader: conf.UploaderConfig{
			MaxFileSize: 10 * 1024 * 1024,
			ChunkSize:   1 * 1024 * 1024,
			FeeRate:     5,
			Chains: []conf.UploaderChainConfig{
				{Name: "mvc", RpcUrl: "http://127.0.0.1:9882", MaxFileSize: 10, ChunkSize: 1, FeeRate: 5},
				{Name: "doge", RpcUrl: "http://127.0.0.1:22555", MaxFileSize: 10, ChunkSizeBytes: 1200, FeeRate: 200000},
			},
			MvcTxVersionGuard: conf.MvcTxVersionGuardConfig{
				Mode:       mode,
				MinVersion: 10,
			},
		},
	}
	conf.RpcConfigMap = map[string]conf.RpcConfig{
		"mvc":     {Url: "http://127.0.0.1:9882"},
		"livenet": {Url: "http://127.0.0.1:9882"},
		"doge":    {Url: "http://127.0.0.1:22555"},
	}
	database.UploaderDB = nil

	t.Cleanup(func() {
		conf.Cfg = prevCfg
		conf.RpcConfigMap = prevRpc
		database.UploaderDB = prevDB
	})
}

type noopConnPool struct{}

func (noopConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) { return nil, nil }
func (noopConnPool) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return nil, nil
}
func (noopConnPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, nil
}
func (noopConnPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row { return nil }

func newDryRunGormDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      noopConnPool{},
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
	})
	if err != nil {
		t.Fatalf("open dry-run gorm db: %v", err)
	}
	return db
}

func TestDirectUpload_RejectsV1BeforeDB(t *testing.T) {
	setupUploaderGuardTestEnv(t, "enforce")
	svc := NewUploadService(nil)

	// database.UploaderDB is nil; early interception must return ErrUnsupportedMvcTxVersion
	// without touching DB or RPC.
	_, err := svc.DirectUpload(&DirectUploadRequest{
		MetaId:   "metaid_test",
		Address:  "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
		FileName: "hello.txt",
		Content:  []byte("hello world"),
		Path:     "/file",
		PreTxHex: makeMinimalRawTxHex(1),
	})
	if !errors.Is(err, node.ErrUnsupportedMvcTxVersion) {
		t.Fatalf("DirectUpload v1 PreTxHex: expected ErrUnsupportedMvcTxVersion, got %v", err)
	}

	// Valid v10 PreTxHex + v1 MergeTxHex must also be rejected before DB.
	_, err = svc.DirectUpload(&DirectUploadRequest{
		MetaId:     "metaid_test",
		Address:    "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
		FileName:   "hello.txt",
		Content:    []byte("hello world"),
		Path:       "/file",
		PreTxHex:   makeMinimalRawTxHex(10),
		MergeTxHex: makeMinimalRawTxHex(1),
	})
	if !errors.Is(err, node.ErrUnsupportedMvcTxVersion) {
		t.Fatalf("DirectUpload v1 MergeTxHex: expected ErrUnsupportedMvcTxVersion, got %v", err)
	}
}

func TestCommitUpload_RejectsV1BeforeDB(t *testing.T) {
	setupUploaderGuardTestEnv(t, "enforce")
	svc := NewUploadService(nil)

	_, err := svc.CommitUpload("file_123", makeMinimalRawTxHex(1))
	if !errors.Is(err, node.ErrUnsupportedMvcTxVersion) {
		t.Fatalf("CommitUpload v1: expected ErrUnsupportedMvcTxVersion, got %v", err)
	}
}

func TestChunkedUpload_RejectsV1BeforeDB(t *testing.T) {
	setupUploaderGuardTestEnv(t, "enforce")
	svc := NewUploadService(nil)
	v1 := makeMinimalRawTxHex(1)
	v10 := makeMinimalRawTxHex(10)

	cases := []struct {
		name  string
		chunk string
		index string
		merge string
	}{
		{"v1 chunkPreTxHex", v1, v10, ""},
		{"v1 indexPreTxHex", v10, v1, ""},
		{"v1 mergeTxHex", v10, v10, v1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ChunkedUpload(&ChunkedUploadRequest{
				MetaId:        "metaid_test",
				Address:       "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
				FileName:      "big.bin",
				Content:       []byte("chunked content"),
				Path:          "/file",
				Chain:         "mvc",
				ChunkPreTxHex: tc.chunk,
				IndexPreTxHex: tc.index,
				MergeTxHex:    tc.merge,
			})
			if !errors.Is(err, node.ErrUnsupportedMvcTxVersion) {
				t.Fatalf("%s: expected ErrUnsupportedMvcTxVersion, got %v", tc.name, err)
			}
		})
	}
}

func TestChunkedUploadForTask_MVCBlockedAndDogeAllowed(t *testing.T) {
	setupUploaderGuardTestEnv(t, "enforce")
	svc := NewUploadService(nil)
	v1 := makeMinimalRawTxHex(1)
	v2 := makeMinimalRawTxHex(2)
	v10 := makeMinimalRawTxHex(10)

	// MVC tasks with v1 pre-txs must be rejected before task DAO Create (UploaderDB is nil).
	mvcCases := []struct {
		name  string
		chunk string
		index string
		merge string
	}{
		{"mvc v1 chunkPreTxHex", v1, v10, ""},
		{"mvc v1 indexPreTxHex", v10, v1, ""},
		{"mvc v1 mergeTxHex", v10, v10, v1},
	}
	for _, tc := range mvcCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.ChunkedUploadForTask(&ChunkedUploadRequest{
				MetaId:        "metaid_test",
				Address:       "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
				FileName:      "big.bin",
				Content:       []byte("chunked content"),
				Path:          "/file",
				Chain:         "mvc",
				ChunkPreTxHex: tc.chunk,
				IndexPreTxHex: tc.index,
				MergeTxHex:    tc.merge,
			})
			if !errors.Is(err, node.ErrUnsupportedMvcTxVersion) {
				t.Fatalf("%s: expected ErrUnsupportedMvcTxVersion, got %v", tc.name, err)
			}
		})
	}

	// Wire dry-run DB so allowed paths can complete task creation cleanly without MySQL.
	database.UploaderDB = newDryRunGormDB(t)

	// DOGE with v2 ChunkPreTxHex must pass completely unaffected.
	dogeResp, err := svc.ChunkedUploadForTask(&ChunkedUploadRequest{
		MetaId:        "metaid_test",
		Address:       "D8vFz4p1L37jdg47HXKtSujChhP9f3doTK",
		FileName:      "doge.bin",
		Content:       []byte("doge content"),
		Path:          "/file",
		Chain:         "doge",
		ChunkPreTxHex: v2,
		MergeTxHex:    v1,
	})
	if err != nil {
		t.Fatalf("DOGE v2 ChunkedUploadForTask unexpected error: %v", err)
	}
	if dogeResp == nil || !strings.HasPrefix(dogeResp.TaskId, "task_doge_") {
		t.Fatalf("unexpected DOGE task response: %+v", dogeResp)
	}

	// MVC with v10 transactions succeeds.
	mvcResp, err := svc.ChunkedUploadForTask(&ChunkedUploadRequest{
		MetaId:        "metaid_test",
		Address:       "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
		FileName:      "mvc.bin",
		Content:       []byte("mvc content"),
		Path:          "/file",
		Chain:         "mvc",
		ChunkPreTxHex: v10,
		IndexPreTxHex: v10,
		MergeTxHex:    v10,
	})
	if err != nil {
		t.Fatalf("MVC v10 ChunkedUploadForTask unexpected error: %v", err)
	}
	if mvcResp == nil || !strings.HasPrefix(mvcResp.TaskId, "task_mvc_") {
		t.Fatalf("unexpected MVC task response: %+v", mvcResp)
	}
}
