package node

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"

	"meta-file-system/conf"
)

// ErrUnsupportedMvcTxVersion indicates an MVC transaction whose version is
// below the configured minimum required version.
var ErrUnsupportedMvcTxVersion = errors.New("unsupported MVC transaction version")

// UnsupportedMvcTxVersionError provides readable version details while
// supporting errors.Is checks against ErrUnsupportedMvcTxVersion.
type UnsupportedMvcTxVersionError struct {
	Version    int32
	MinVersion int32
}

func (e *UnsupportedMvcTxVersionError) Error() string {
	return fmt.Sprintf("MVC transaction version %d is not supported; minimum required version is %d", e.Version, e.MinVersion)
}

func (e *UnsupportedMvcTxVersionError) Unwrap() error {
	return ErrUnsupportedMvcTxVersion
}

// IsMvcBroadcastChain reports whether chain identifies an MVC broadcast target.
// Legacy single-chain uploader paths pass conf.Cfg.Net (e.g. "livenet", "mainnet",
// "testnet"), while multi-chain paths pass "mvc" or "doge".
// Non-MVC chains such as DOGE and BTC always return false.
func IsMvcBroadcastChain(chain string) bool {
	switch strings.ToLower(strings.TrimSpace(chain)) {
	case "", "mvc", "livenet", "mainnet", "testnet", "regtest":
		return true
	case "doge", "dogecoin", "btc", "bitcoin":
		return false
	default:
		return false
	}
}

// ParseRawTxVersion parses the 4-byte little-endian nVersion prefix from a raw
// hex-encoded transaction without panicking on short or malformed input.
func ParseRawTxVersion(txHex string) (int32, error) {
	trimmed := strings.TrimSpace(txHex)
	if len(trimmed) < 8 {
		return 0, fmt.Errorf("raw transaction hex too short: need at least 8 hex characters, got %d", len(trimmed))
	}
	prefixBytes, err := hex.DecodeString(trimmed[:8])
	if err != nil {
		return 0, fmt.Errorf("invalid raw transaction hex version prefix: %w", err)
	}
	return int32(binary.LittleEndian.Uint32(prefixBytes)), nil
}

// ValidateMvcTxVersion validates that an MVC transaction meets the configured
// minimum version requirement for uploader broadcast standardization.
// Non-MVC chains (e.g. DOGE, BTC) and mode="off" are always allowed through.
func ValidateMvcTxVersion(chain, txHex, stage string) error {
	if !IsMvcBroadcastChain(chain) {
		return nil
	}

	guardCfg := conf.GetMvcTxVersionGuardConfig()
	if guardCfg.Mode == conf.MvcTxVersionGuardModeOff {
		return nil
	}

	version, err := ParseRawTxVersion(txHex)
	if err != nil {
		log.Printf("[MVC-VERSION-GUARD] mode=%s stage=%s chain=%s parse_error=%v tx_prefix=%s",
			guardCfg.Mode, stage, chain, err, txHexLogPrefix(txHex))
		if guardCfg.Mode == conf.MvcTxVersionGuardModeEnforce {
			return fmt.Errorf("failed to parse MVC transaction version: %w", err)
		}
		return nil
	}

	if version < guardCfg.MinVersion {
		log.Printf("[MVC-VERSION-GUARD] mode=%s stage=%s chain=%s version=%d min_version=%d tx_prefix=%s",
			guardCfg.Mode, stage, chain, version, guardCfg.MinVersion, txHexLogPrefix(txHex))
		if guardCfg.Mode == conf.MvcTxVersionGuardModeEnforce {
			return &UnsupportedMvcTxVersionError{
				Version:    version,
				MinVersion: guardCfg.MinVersion,
			}
		}
	}

	return nil
}

func txHexLogPrefix(txHex string) string {
	trimmed := strings.TrimSpace(txHex)
	if len(trimmed) > 16 {
		return trimmed[:16]
	}
	return trimmed
}
