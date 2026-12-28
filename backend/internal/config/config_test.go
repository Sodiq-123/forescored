package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Parallel()
	cfg, err := Load(func(k string) string {
		switch k {
		case "APP_URL":
			return "https://example.com/"
		case "MEMBER_AI_RUNS_PER_DAY":
			return "0" // switches the feature off
		case "CACHE_MAX_AGE":
			return "45m"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppURL != "https://example.com" || cfg.MemberAIRuns != 0 || cfg.CacheMaxAge != 45*time.Minute || cfg.Signup != "invite" || !cfg.BackgroundJobs || cfg.ScheduledAI != 40 {
		t.Errorf("got %+v", cfg)
	}
}

func TestLoadReportsEveryBadSetting(t *testing.T) {
	t.Parallel()
	bad := map[string]string{
		"SIGNUP": "opne", "TIMEZONE": "Lagos", "RUN_TIMES": "07:30,7pm", "TRUST_PROXY": "yes please",
		"RESEARCH_BUDGET_USD": "NaN", "POOLED_YEARS": "0", "SCHEDULED_AI_LIMIT": "-5", "TRUSTED_PROXIES": "-1", "CACHE_MAX_AGE": "3 hours",
	}
	_, err := Load(func(k string) string { return bad[k] })
	if err == nil {
		t.Fatal("no error")
	}
	for k := range bad {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("%s not reported in: %v", k, err)
		}
	}
}

func TestTrustedProxies(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		old, count string
		want       int
	}{
		{"", "", 0}, {"false", "", 0}, {"true", "", 1}, // TRUST_PROXY alone works as before
		{"", "2", 2}, {"false", "2", 2}, {"true", "2", 2}, {"true", "0", 0},
	} {
		cfg, err := Load(func(k string) string { return map[string]string{"TRUST_PROXY": c.old, "TRUSTED_PROXIES": c.count}[k] })
		if err != nil || cfg.TrustedProxies != c.want {
			t.Errorf("TRUST_PROXY=%q TRUSTED_PROXIES=%q: %d %v, want %d", c.old, c.count, cfg.TrustedProxies, err, c.want)
		}
	}
}

func TestDotEnv(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, second := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for path, text := range map[string]string{first: "# note\nA=one\nKEY=\"secret\"\n", second: "A=two\nB=three\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	getenv, err := DotEnv(func(k string) (string, bool) { return "", k == "KEY" }, first, second, filepath.Join(dir, "missing"))
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"A": "one", "B": "three", "KEY": "", "C": ""} {
		if got := getenv(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}
