package node

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log"
	"strings"
	"sync/atomic"
	"testing"

	"meta-file-system/conf"
)

func makeVersionTxHex(version int32) string {
	buf := make([]byte, 10)
	binary.LittleEndian.PutUint32(buf[:4], uint32(version))
	// 0 inputs, 0 outputs, locktime 0 -> valid minimal serialized tx
	return hex.EncodeToString(buf)
}

func withGuardConfig(t *testing.T, mode string, minVersion int32) {
	t.Helper()
	prev := conf.Cfg
	conf.Cfg = &conf.Config{
		Net: "livenet",
		Uploader: conf.UploaderConfig{
			MvcTxVersionGuard: conf.MvcTxVersionGuardConfig{
				Mode:       mode,
				MinVersion: minVersion,
			},
		},
	}
	t.Cleanup(func() { conf.Cfg = prev })
}

func TestIsMvcBroadcastChain(t *testing.T) {
	mvcChains := []string{"", "mvc", "MVC", " mvc ", "livenet", "LIVENET", "mainnet", "MainNet", "testnet", "Testnet", "regtest", "REGTEST"}
	for _, chain := range mvcChains {
		if !IsMvcBroadcastChain(chain) {
			t.Errorf("IsMvcBroadcastChain(%q) = false, want true", chain)
		}
	}

	nonMvcChains := []string{"doge", "DOGE", "dogecoin", "Dogecoin", "btc", "BTC", "bitcoin", "Bitcoin", "eth"}
	for _, chain := range nonMvcChains {
		if IsMvcBroadcastChain(chain) {
			t.Errorf("IsMvcBroadcastChain(%q) = true, want false", chain)
		}
	}
}

func TestParseRawTxVersion(t *testing.T) {
	validVersions := []int32{1, 2, 9, 10, 11}
	for _, want := range validVersions {
		txHex := "  " + makeVersionTxHex(want) + "\n"
		got, err := ParseRawTxVersion(txHex)
		if err != nil {
			t.Fatalf("ParseRawTxVersion(v%d) unexpected error: %v", want, err)
		}
		if got != want {
			t.Fatalf("ParseRawTxVersion(v%d) = %d, want %d", want, got, want)
		}
	}

	malformed := []string{"", "   ", "01", "010000", "zzzzzzzz", "0100000g", "not-valid-hex"}
	for _, bad := range malformed {
		_, err := ParseRawTxVersion(bad)
		if err == nil {
			t.Errorf("ParseRawTxVersion(%q) expected error, got nil", bad)
		}
	}
}

func TestValidateMvcTxVersion_Modes(t *testing.T) {
	v1 := makeVersionTxHex(1)
	v2 := makeVersionTxHex(2)
	v9 := makeVersionTxHex(9)
	v10 := makeVersionTxHex(10)
	v11 := makeVersionTxHex(11)

	t.Run("off allows everything", func(t *testing.T) {
		withGuardConfig(t, "off", 10)
		for _, txHex := range []string{v1, v2, v9, v10, v11, "bad"} {
			if err := ValidateMvcTxVersion("mvc", txHex, "test_off"); err != nil {
				t.Fatalf("mode=off expected nil for %q, got %v", txHex, err)
			}
		}
	})

	t.Run("warn logs warning and allows v<10", func(t *testing.T) {
		withGuardConfig(t, "warn", 10)
		var buf bytes.Buffer
		origOut := log.Writer()
		log.SetOutput(&buf)
		t.Cleanup(func() { log.SetOutput(origOut) })

		for _, txHex := range []string{v1, v2, v9} {
			if err := ValidateMvcTxVersion("mvc", txHex, "test_warn"); err != nil {
				t.Fatalf("mode=warn expected nil for %q, got %v", txHex, err)
			}
		}
		if !strings.Contains(buf.String(), "[MVC-VERSION-GUARD] mode=warn stage=test_warn chain=mvc") {
			t.Fatalf("expected [MVC-VERSION-GUARD] warning log, got: %s", buf.String())
		}
		for _, txHex := range []string{v10, v11} {
			if err := ValidateMvcTxVersion("mvc", txHex, "test_warn"); err != nil {
				t.Fatalf("mode=warn expected nil for valid tx %q, got %v", txHex, err)
			}
		}
	})

	t.Run("enforce blocks v1/v2/v9 and allows v10/v11", func(t *testing.T) {
		withGuardConfig(t, "enforce", 10)
		var buf bytes.Buffer
		origOut := log.Writer()
		log.SetOutput(&buf)
		t.Cleanup(func() { log.SetOutput(origOut) })

		for _, tc := range []struct {
			ver   int32
			txHex string
		}{
			{1, v1},
			{2, v2},
			{9, v9},
		} {
			err := ValidateMvcTxVersion("mvc", tc.txHex, "test_enforce")
			if !errors.Is(err, ErrUnsupportedMvcTxVersion) {
				t.Fatalf("v%d: expected ErrUnsupportedMvcTxVersion, got %v", tc.ver, err)
			}
			if !strings.Contains(err.Error(), "minimum required version is 10") {
				t.Fatalf("v%d: unexpected error message: %q", tc.ver, err.Error())
			}
		}
		if !strings.Contains(buf.String(), "[MVC-VERSION-GUARD] mode=enforce stage=test_enforce chain=mvc version=1 min_version=10") {
			t.Fatalf("expected structured guard log, got: %s", buf.String())
		}

		for _, txHex := range []string{v10, v11} {
			if err := ValidateMvcTxVersion("mvc", txHex, "test_enforce"); err != nil {
				t.Fatalf("mode=enforce expected nil for %q, got %v", txHex, err)
			}
		}

		// Malformed / short hex must return an error cleanly without panicking.
		for _, bad := range []string{"", "0100", "zzzzzzzz"} {
			if err := ValidateMvcTxVersion("mvc", bad, "test_enforce_bad"); err == nil {
				t.Fatalf("mode=enforce expected parse error for %q, got nil", bad)
			}
		}
	})
}

func TestValidateMvcTxVersion_Chains(t *testing.T) {
	withGuardConfig(t, "enforce", 10)
	v1 := makeVersionTxHex(1)
	v2 := makeVersionTxHex(2)
	v10 := makeVersionTxHex(10)

	for _, chain := range []string{"mvc", "livenet", "mainnet", "testnet"} {
		if err := ValidateMvcTxVersion(chain, v1, "chain_test"); !errors.Is(err, ErrUnsupportedMvcTxVersion) {
			t.Errorf("chain=%q v1: expected ErrUnsupportedMvcTxVersion, got %v", chain, err)
		}
		if err := ValidateMvcTxVersion(chain, v10, "chain_test"); err != nil {
			t.Errorf("chain=%q v10: expected nil, got %v", chain, err)
		}
	}

	for _, chain := range []string{"doge", "dogecoin", "btc", "bitcoin"} {
		if err := ValidateMvcTxVersion(chain, v1, "chain_test"); err != nil {
			t.Errorf("chain=%q v1: expected nil (non-MVC must not be blocked), got %v", chain, err)
		}
		if err := ValidateMvcTxVersion(chain, v2, "chain_test"); err != nil {
			t.Errorf("chain=%q v2: expected nil (non-MVC must not be blocked), got %v", chain, err)
		}
	}
}

func TestBroadcastTxResilient_EnforceGuardBlocksWithoutRetryOrFallback(t *testing.T) {
	withGuardConfig(t, "enforce", 10)

	if isTransientBroadcastError(ErrUnsupportedMvcTxVersion) {
		t.Fatal("ErrUnsupportedMvcTxVersion must not be treated as transient")
	}

	origMvcCfg, hasMvc := conf.RpcConfigMap["mvc"]
	origLiveCfg, hasLive := conf.RpcConfigMap["livenet"]
	conf.RpcConfigMap["mvc"] = conf.RpcConfig{
		Url:         "http://primary.invalid:9882",
		FallbackUrl: "http://fallback.invalid:9882",
	}
	conf.RpcConfigMap["livenet"] = conf.RpcConfig{
		Url:         "http://primary.invalid:9882",
		FallbackUrl: "http://fallback.invalid:9882",
	}
	t.Cleanup(func() {
		if hasMvc {
			conf.RpcConfigMap["mvc"] = origMvcCfg
		} else {
			delete(conf.RpcConfigMap, "mvc")
		}
		if hasLive {
			conf.RpcConfigMap["livenet"] = origLiveCfg
		} else {
			delete(conf.RpcConfigMap, "livenet")
		}
	})

	var primaryCalls int32
	var fallbackCalls int32
	withShortBackoff(t, func() {
		origPrimary := broadcastOnce
		origFallback := broadcastFallback
		broadcastOnce = func(chain, txHex string) (string, error) {
			atomic.AddInt32(&primaryCalls, 1)
			return "txid_ok", nil
		}
		broadcastFallback = func(u, user, pass, txHex string) (string, error) {
			atomic.AddInt32(&fallbackCalls, 1)
			return "fallback_ok", nil
		}
		t.Cleanup(func() {
			broadcastOnce = origPrimary
			broadcastFallback = origFallback
		})

		v1 := makeVersionTxHex(1)
		for _, chain := range []string{"mvc", "livenet", "mainnet", "testnet"} {
			_, err := BroadcastTxResilient(chain, v1)
			if !errors.Is(err, ErrUnsupportedMvcTxVersion) {
				t.Fatalf("chain=%q: expected ErrUnsupportedMvcTxVersion, got %v", chain, err)
			}
		}
		if got := atomic.LoadInt32(&primaryCalls); got != 0 {
			t.Fatalf("primary RPC calls = %d, want 0 when blocked by version guard", got)
		}
		if got := atomic.LoadInt32(&fallbackCalls); got != 0 {
			t.Fatalf("fallback RPC calls = %d, want 0 when blocked by version guard", got)
		}

		// MVC v10 passes through to primary once.
		txID, err := BroadcastTxResilient("mvc", makeVersionTxHex(10))
		if err != nil || txID != "txid_ok" {
			t.Fatalf("mvc v10: got txID=%q err=%v, want txid_ok/nil", txID, err)
		}
		if got := atomic.LoadInt32(&primaryCalls); got != 1 {
			t.Fatalf("expected 1 primary call for mvc v10, got %d", got)
		}

		// DOGE v1 and v2 are never blocked.
		for _, ver := range []int32{1, 2} {
			txID, err := BroadcastTxResilient("doge", makeVersionTxHex(ver))
			if err != nil || txID != "txid_ok" {
				t.Fatalf("doge v%d: got txID=%q err=%v, want txid_ok/nil", ver, txID, err)
			}
		}
		if got := atomic.LoadInt32(&primaryCalls); got != 3 {
			t.Fatalf("expected 3 total primary calls (1 mvc v10 + 2 doge), got %d", got)
		}
	})
}

func TestRpcServiceBroadcastGuards(t *testing.T) {
	withGuardConfig(t, "enforce", 10)
	v1 := makeVersionTxHex(1)
	v2 := makeVersionTxHex(2)
	v10 := makeVersionTxHex(10)

	if _, err := BroadcastTx("mvc", v1); !errors.Is(err, ErrUnsupportedMvcTxVersion) {
		t.Fatalf("BroadcastTx v1: expected ErrUnsupportedMvcTxVersion, got %v", err)
	}
	if _, err := BroadcastTxBatch("livenet", v10, v1); !errors.Is(err, ErrUnsupportedMvcTxVersion) {
		t.Fatalf("BroadcastTxBatch v1: expected ErrUnsupportedMvcTxVersion, got %v", err)
	}
	if _, err := BroadcastTxBatchWithOptions("mainnet", TxOption{Hex: v10}, TxOption{Hex: v2}); !errors.Is(err, ErrUnsupportedMvcTxVersion) {
		t.Fatalf("BroadcastTxBatchWithOptions v2: expected ErrUnsupportedMvcTxVersion, got %v", err)
	}
}
