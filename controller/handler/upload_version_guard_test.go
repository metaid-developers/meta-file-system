package handler

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"meta-file-system/conf"
	"meta-file-system/controller/respond"
	"meta-file-system/database"
	"meta-file-system/service/upload_service"
)

func makeHandlerTestTxHex(version int32) string {
	buf := make([]byte, 10)
	binary.LittleEndian.PutUint32(buf[:4], uint32(version))
	return hex.EncodeToString(buf)
}

func setupHandlerGuardTest(t *testing.T) *UploadHandler {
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
			},
			MvcTxVersionGuard: conf.MvcTxVersionGuardConfig{
				Mode:       conf.MvcTxVersionGuardModeEnforce,
				MinVersion: 10,
			},
		},
	}
	conf.RpcConfigMap = map[string]conf.RpcConfig{
		"mvc":     {Url: "http://127.0.0.1:9882"},
		"livenet": {Url: "http://127.0.0.1:9882"},
	}
	database.UploaderDB = nil

	t.Cleanup(func() {
		conf.Cfg = prevCfg
		conf.RpcConfigMap = prevRpc
		database.UploaderDB = prevDB
	})

	return NewUploadHandler(upload_service.NewUploadService(nil))
}

func assertUnsupportedTxVersionResponse(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
	var msg respond.Message
	if err := json.Unmarshal(w.Body.Bytes(), &msg); err != nil {
		t.Fatalf("decode response: %v (body=%s)", err, w.Body.String())
	}
	if msg.Code != respond.CodeUnsupportedTxVersion {
		t.Fatalf("code = %d, want %d (body=%s)", msg.Code, respond.CodeUnsupportedTxVersion, w.Body.String())
	}
	if msg.ErrorCode != respond.ErrorCodeUnsupportedTxVersion {
		t.Fatalf("errorCode = %q, want %q (body=%s)", msg.ErrorCode, respond.ErrorCodeUnsupportedTxVersion, w.Body.String())
	}
}

func TestUploadHandlers_UnsupportedMvcTxVersionMapping(t *testing.T) {
	h := setupHandlerGuardTest(t)
	v1 := makeHandlerTestTxHex(1)
	v10 := makeHandlerTestTxHex(10)
	b64 := base64.StdEncoding.EncodeToString([]byte("hello"))

	t.Run("DirectUpload", func(t *testing.T) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "test.txt")
		_, _ = fw.Write([]byte("hello"))
		_ = mw.WriteField("path", "/file")
		_ = mw.WriteField("preTxHex", v1)
		_ = mw.Close()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/files/direct-upload", &body)
		c.Request.Header.Set("Content-Type", mw.FormDataContentType())
		h.DirectUpload(c)
		assertUnsupportedTxVersionResponse(t, w)
	})

	t.Run("CommitUpload", func(t *testing.T) {
		payload, _ := json.Marshal(CommitUploadRequest{
			FileId:      "file_1",
			SignedRawTx: v1,
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/files/commit-upload", bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		h.CommitUpload(c)
		assertUnsupportedTxVersionResponse(t, w)
	})

	t.Run("ChunkedUpload", func(t *testing.T) {
		payload, _ := json.Marshal(ChunkedUploadRequest{
			MetaId:        "metaid_1",
			Address:       "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
			FileName:      "test.txt",
			Content:       b64,
			Path:          "/file",
			ChunkPreTxHex: v1,
			IndexPreTxHex: v10,
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/files/chunked-upload", bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		h.ChunkedUpload(c)
		assertUnsupportedTxVersionResponse(t, w)
	})

	t.Run("ChunkedUploadForTask", func(t *testing.T) {
		payload, _ := json.Marshal(ChunkedUploadForTaskRequest{
			MetaId:        "metaid_1",
			Address:       "1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa",
			FileName:      "test.txt",
			Content:       b64,
			Path:          "/file",
			Chain:         "mvc",
			ChunkPreTxHex: v1,
			IndexPreTxHex: v10,
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/files/chunked-upload-task", bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		h.ChunkedUploadForTask(c)
		assertUnsupportedTxVersionResponse(t, w)
	})
}
