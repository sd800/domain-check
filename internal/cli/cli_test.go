package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sd800/domain-check/internal/output"
)

func TestLanguageSelectors(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		for _, prefix := range []string{"", "-", "--"} {
			for _, args := range [][]string{{prefix + lang, "example.com"}, {"example.com", prefix + lang}} {
				o, err := parseArgs(args, output.English)
				if err != nil || string(o.lang) != lang || o.domain != "example.com" {
					t.Errorf("%v: %+v, %v", args, o, err)
				}
			}
		}
	}
	o, err := parseArgs([]string{"en", "example.com", "--zh"}, output.English)
	if err != nil || o.lang != output.Chinese {
		t.Fatalf("%+v, %v", o, err)
	}
	for _, args := range [][]string{{"---zh", "example.com"}, {"one.com", "two.com"}, {"--server", "registrar.test"}} {
		if _, err := parseArgs(args, output.English); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestCommandNamesTakePrecedenceAndLeadingDotForcesLookup(t *testing.T) {
	for _, name := range []string{"setup", "update", "uninstall", "help", "version", "en", "zh", "auto-lang"} {
		command, err := parseArgs([]string{name}, output.English)
		if err != nil || command.domain != "" {
			t.Fatal(name, command, err)
		}
		query, err := parseArgs([]string{"." + name}, output.English)
		if err != nil || query.domain != name || query.setup || query.update || query.uninstall || query.help || query.version || query.preference != "" {
			t.Fatal("leading dot did not force a TLD lookup", name, query, err)
		}
	}
	for input, want := range map[string]string{"auto": "auto", "cn": "cn", ".com": "com", ".github.io": "github.io"} {
		o, err := parseArgs([]string{input}, output.English)
		if err != nil || o.domain != want || o.preference != "" {
			t.Fatal(input, o, err)
		}
	}
	for _, prefix := range []string{"", "-", "--"} {
		o, err := parseArgs([]string{prefix + "auto-lang", "cn"}, output.Chinese)
		if err != nil || o.preference != automaticLanguage || o.domain != "cn" || o.lang != output.Chinese {
			t.Fatal(o, err)
		}
	}
	for _, old := range []string{"-auto", "--auto"} {
		if _, err := parseArgs([]string{old}, output.English); err == nil {
			t.Fatal("old language selector still active", old)
		}
	}
}

func TestURLArgumentsWithLanguageSelectors(t *testing.T) {
	for _, args := range [][]string{
		{"https://www.example.com/path?item=1", "zh"},
		{"--zh", "https://www.example.com:8443/path#section"},
		{"zh", "alice:123456@www.example.com"},
		{"site:example.com", "zh"},
		{"www.example.com", "zh"},
		{"--zh", "site:www2.mail.example.com"},
		{"zh", `http//www\.example.com`},
		{"zh", "http//www.example.com"},
		{"zh", `https：//www\.example.com`},
	} {
		o, err := parseArgs(args, output.English)
		if err != nil || o.domain != "example.com" || o.lang != output.Chinese {
			t.Fatalf("%v: %+v, %v", args, o, err)
		}
	}
}

func TestNoDomainShowsOfflineIntroduction(t *testing.T) {
	for _, test := range []struct {
		name, locale, usage string
		args                []string
	}{
		{"English device", "en_US.UTF-8", "Usage:", nil},
		{"Chinese device", "zh_CN.UTF-8", "用法:", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("LC_ALL", test.locale)
			t.Setenv("DOMAIN_CONFIG_DIR", t.TempDir())
			cache := t.TempDir()
			t.Setenv("DOMAIN_CACHE_DIR", cache)
			// Even without a usable network context, the installation check succeeds.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			var out, errOut bytes.Buffer
			if code := Run(ctx, test.args, &out, &errOut, "26.10.21.3"); code != 0 || errOut.Len() != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut.String())
			}
			for _, want := range []string{"Domain Check from Registries\nversion 26.10.21.3\n© 2026 Songming.org\n", test.usage, "domain example.com", "domain zh example.com", "domain --help"} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q in %q", want, out.String())
				}
			}
			entries, err := os.ReadDir(cache)
			if err != nil || len(entries) != 0 {
				t.Fatalf("installation check touched cache: %v, %v", entries, err)
			}
		})
	}
}

func TestLocale(t *testing.T) {
	for locale, want := range map[string]output.Language{"zh_CN.UTF-8": output.Chinese, "zh-Hant-TW": output.Chinese, "en_US.UTF-8": output.English, "C": output.English, "fr_FR": output.English} {
		if got := languageFor(locale); got != want {
			t.Errorf("%s: %s", locale, got)
		}
	}
	if got := firstAppleLanguage("(\n    \"zh-Hans-CN\",\n    \"en-US\"\n)"); got != "zh-Hans-CN" {
		t.Fatal(got)
	}
}

func TestHelpAndVersionDoNotQuery(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	config := t.TempDir()
	t.Setenv("DOMAIN_CONFIG_DIR", config)
	t.Setenv("DOMAIN_CACHE_DIR", t.TempDir())
	for _, args := range [][]string{{"--version"}, {"--help"}, {"zh", "--help"}} {
		var out, errOut bytes.Buffer
		if code := Run(context.Background(), args, &out, &errOut, "26.10.21.1"); code != 0 || out.Len() == 0 || errOut.Len() != 0 {
			t.Fatalf("%v: %d, %s, %s", args, code, &out, &errOut)
		}
	}
	if files, err := os.ReadDir(config); err != nil || len(files) != 0 {
		t.Fatalf("help/version saved a temporary language: %v, %v", files, err)
	}
}
