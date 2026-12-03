package conf

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeMvcTxVersionGuardConfig(t *testing.T) {
	cases := []struct {
		name            string
		input           MvcTxVersionGuardConfig
		wantMode        string
		wantMinVersion  int32
		wantInvalidMode bool
	}{
		{
			name:            "empty defaults to warn and min 10",
			input:           MvcTxVersionGuardConfig{},
			wantMode:        MvcTxVersionGuardModeWarn,
			wantMinVersion:  10,
			wantInvalidMode: false,
		},
		{
			name:            "off case-insensitive with whitespace",
			input:           MvcTxVersionGuardConfig{Mode: "  OFF ", MinVersion: 10},
			wantMode:        MvcTxVersionGuardModeOff,
			wantMinVersion:  10,
			wantInvalidMode: false,
		},
		{
			name:            "warn case-insensitive",
			input:           MvcTxVersionGuardConfig{Mode: "Warn", MinVersion: 0},
			wantMode:        MvcTxVersionGuardModeWarn,
			wantMinVersion:  10,
			wantInvalidMode: false,
		},
		{
			name:            "enforce with custom min version",
			input:           MvcTxVersionGuardConfig{Mode: "ENFORCE", MinVersion: 12},
			wantMode:        MvcTxVersionGuardModeEnforce,
			wantMinVersion:  12,
			wantInvalidMode: false,
		},
		{
			name:            "invalid mode falls back to warn and negative min defaults to 10",
			input:           MvcTxVersionGuardConfig{Mode: "strict", MinVersion: -3},
			wantMode:        MvcTxVersionGuardModeWarn,
			wantMinVersion:  10,
			wantInvalidMode: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, invalid := NormalizeMvcTxVersionGuardConfig(tc.input)
			if got.Mode != tc.wantMode || got.MinVersion != tc.wantMinVersion || invalid != tc.wantInvalidMode {
				t.Fatalf("got=(%+v, invalid=%v), want=(mode=%s min=%d invalid=%v)",
					got, invalid, tc.wantMode, tc.wantMinVersion, tc.wantInvalidMode)
			}
		})
	}
}

func TestGetMvcTxVersionGuardConfig_NilCfgDefaults(t *testing.T) {
	prev := Cfg
	Cfg = nil
	t.Cleanup(func() { Cfg = prev })

	got := GetMvcTxVersionGuardConfig()
	if got.Mode != MvcTxVersionGuardModeWarn || got.MinVersion != DefaultMvcTxMinVersion {
		t.Fatalf("got %+v, want mode=%s min=%d", got, MvcTxVersionGuardModeWarn, DefaultMvcTxMinVersion)
	}
}

func TestInitConfig_LoadsExampleMvcTxVersionGuard(t *testing.T) {
	prevCfg := Cfg
	prevEnv := SystemEnvironmentEnum
	prevMap := make(map[string]RpcConfig, len(RpcConfigMap))
	for k, v := range RpcConfigMap {
		prevMap[k] = v
	}
	t.Cleanup(func() {
		Cfg = prevCfg
		SystemEnvironmentEnum = prevEnv
		RpcConfigMap = prevMap
	})

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Dir(cwd)
	if err := os.Chdir(repoRoot); err != nil {
		t.Fatalf("chdir repo root: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	SystemEnvironmentEnum = ExampleEnvironmentEnum
	if err := InitConfig(); err != nil {
		t.Fatalf("InitConfig failed: %v", err)
	}
	if Cfg.Uploader.MvcTxVersionGuard.Mode != MvcTxVersionGuardModeEnforce {
		t.Fatalf("example guard mode = %q, want %q", Cfg.Uploader.MvcTxVersionGuard.Mode, MvcTxVersionGuardModeEnforce)
	}
	if Cfg.Uploader.MvcTxVersionGuard.MinVersion != 10 {
		t.Fatalf("example guard min_version = %d, want 10", Cfg.Uploader.MvcTxVersionGuard.MinVersion)
	}
}
