package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPayloadPreservesDomainSemantics(t *testing.T) {
	got, err := parsePayload([]byte("payload:\n  - Example.COM\n  - '+.example.com'\n  - Example.COM\n"), "domain")
	if err != nil || !reflect.DeepEqual(got, []string{"+.example.com", "example.com"}) {
		t.Fatalf("payload = %v, %v", got, err)
	}
}

func TestInvalidPayloadRejected(t *testing.T) {
	for _, tc := range []struct{ name, behavior, input string }{
		{"invalid CIDR", "ipcidr", "payload: [132203]"},
		{"bare IP", "ipcidr", "payload: ['1.1.1.1']"},
		{"bad prefix", "ipcidr", "payload: ['192.168.0.0/99']"},
		{"URL in domain", "domain", "payload: ['https://example.com']"},
		{"classical in domain", "domain", "payload: ['DOMAIN,example.com']"},
		{"empty", "domain", "payload: []"},
		{"full config", "domain", "rules: ['MATCH,PROXY']"},
		{"duplicate keys", "domain", "payload: ['a.com']\npayload: ['b.com']"},
		{"multiple documents", "domain", "payload: ['a.com']\n---\npayload: ['b.com']"},
		{"unsupported behavior", "classical", "payload: ['a.com']"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parsePayload([]byte(tc.input), tc.behavior); err == nil {
				t.Fatal("accepted invalid payload")
			}
		})
	}
}

func TestCanonicalIPv4AndIPv6(t *testing.T) {
	got, err := parsePayload([]byte("payload: ['2001:0db8:0000::/32', '192.168.1.1/24', '192.168.1.0/24']"), "ipcidr")
	if err != nil || !reflect.DeepEqual(got, []string{"192.168.1.0/24", "2001:db8::/32"}) {
		t.Fatalf("%v, %v", got, err)
	}
}

func TestMRSRoundTripMatches(t *testing.T) {
	for _, tc := range []struct {
		behavior string
		entries  []string
		host, ip string
		want     bool
	}{
		{"domain", []string{"example.com"}, "www.example.com", "", false},
		{"domain", []string{"+.example.com"}, "www.example.com", "", true},
		{"domain", []string{"+.example.com"}, "evil-example.com", "", false},
		{"ipcidr", []string{"192.168.0.0/16", "fd00::/8"}, "", "fd01::123", true},
		{"ipcidr", []string{"192.168.0.0/16"}, "", "8.8.8.8", false},
	} {
		mrs, err := compileMRS(tc.behavior, tc.entries)
		if err != nil {
			t.Fatal(err)
		}
		again, err := compileMRS(tc.behavior, tc.entries)
		if err != nil || !bytes.Equal(mrs, again) {
			t.Fatal("non-deterministic MRS")
		}
		matcher, err := readMRS(tc.behavior, mrs)
		if err != nil {
			t.Fatal(err)
		}
		if got := matches(matcher, tc.host, tc.ip); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.behavior, got, tc.want)
		}
	}
}

func TestCorruptMRSRejected(t *testing.T) {
	valid, err := compileMRS("domain", []string{"+.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{nil, []byte("not mrs"), valid[:len(valid)/2]} {
		if _, err := readMRS("domain", data); err == nil {
			t.Fatal("accepted corrupt MRS")
		}
	}
	if _, err := readMRS("ipcidr", valid); err == nil {
		t.Fatal("accepted wrong behavior")
	}
}

func TestOverridesDoNotMutateSource(t *testing.T) {
	input := []string{"+.kimi.ai", "+.openai.com"}
	got, err := applyPatch("domain", input, Patch{Add: []string{"+.claude.com"}, Remove: []string{"+.kimi.ai"}})
	if err != nil || !reflect.DeepEqual(got, []string{"+.claude.com", "+.openai.com"}) {
		t.Fatalf("%v, %v", got, err)
	}
	if input[0] != "+.kimi.ai" {
		t.Fatal("mutated upstream input")
	}
}

func TestManifestRejectsTamperingAndUnsafePaths(t *testing.T) {
	dir := t.TempDir()
	data := []byte("payload: ['+.example.com']\n")
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), data, 0644); err != nil {
		t.Fatal(err)
	}
	f := Artifact{Path: "sample.yaml", SHA256: digest(data), Bytes: int64(len(data))}
	if err := verifyFile(dir, f); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.yaml"), []byte("corrupt"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := verifyFile(dir, f); err == nil {
		t.Fatal("accepted modified artifact")
	}
	for _, path := range []string{"../sample.yaml", "/tmp/sample.yaml", "a/../../b", "https://example.com/a", "a\\b"} {
		f.Path = path
		if err := verifyFile(dir, f); err == nil {
			t.Fatalf("accepted path %q", path)
		}
	}
}

func sampleBuild(t *testing.T) (Config, map[string]Patch, Lock, map[string][]byte) {
	t.Helper()
	s := Source{ID: "ai", Repository: "MetaCubeX/meta-rules-dat", Ref: "meta", Path: "geo/geosite/test.yaml", Behavior: "domain", MinRules: 1}
	input := []byte("payload: ['+.openai.com', '+.kimi.ai']\n")
	cfg := Config{SchemaVersion: 1, Repository: "zerovoxxx/AKClash-rules", Sources: []Source{s}, Packages: []Package{
		{ID: "ai-cn-domain", Behavior: "domain"}, {ID: "ai-proxy-domain", Behavior: "domain", Sources: []string{"ai"}},
	}, Routing: []Route{{Type: "personal"}, {Type: "remote"}, {Type: "rule-set", Provider: "ai-cn-domain", Target: "DIRECT"}, {Type: "rule-set", Provider: "ai-proxy-domain", Target: "PROXY"}, {Type: "match", Target: "PROXY"}}}
	patches := map[string]Patch{"ai-cn-domain": {Add: []string{"+.kimi.ai"}}, "ai-proxy-domain": {Remove: []string{"+.kimi.ai"}}}
	lock := Lock{SchemaVersion: 1, Sources: []LockedSource{{Source: s, Revision: "3183259a6636ad3ab4623917d6b01f42ad443aaf", SHA256: digest(input), Bytes: int64(len(input))}}}
	return cfg, patches, lock, map[string][]byte{"ai": input}
}

func TestBuildReproducibleAndChecksFixtures(t *testing.T) {
	cfg, patches, lock, inputs := sampleBuild(t)
	first, err := generate(cfg, patches, lock, inputs, "generator-hash")
	if err != nil {
		t.Fatal(err)
	}
	second, err := generate(cfg, patches, lock, inputs, "generator-hash")
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("build is not reproducible")
	}
	fixtures := []Fixture{{Name: "domestic AI", Host: "api.kimi.ai", Target: "DIRECT", Provider: "ai-cn-domain"}, {Name: "overseas AI", Host: "chat.openai.com", Target: "PROXY", Provider: "ai-proxy-domain"}}
	if err = checkFixtures(first, fixtures); err != nil {
		t.Fatal(err)
	}
	fixtures[0].Target = "PROXY"
	if err = checkFixtures(first, fixtures); err == nil {
		t.Fatal("wrong routing expectation went undetected")
	}
}

func TestBuildRejectsBadInputsAndReferences(t *testing.T) {
	for _, mutation := range []string{"source hash", "empty source", "unknown provider", "unknown source", "unsafe ID", "unsupported target", "mixed case rule target", "mixed case fallback", "early match"} {
		t.Run(mutation, func(t *testing.T) {
			cfg, patches, lock, inputs := sampleBuild(t)
			switch mutation {
			case "source hash":
				lock.Sources[0].SHA256 = "bad"
			case "empty source":
				inputs["ai"] = []byte("payload: []")
			case "unknown provider":
				cfg.Routing[2].Provider = "missing"
			case "unknown source":
				cfg.Packages[1].Sources[0] = "missing"
			case "unsafe ID":
				cfg.Packages[0].ID = "../escape"
			case "unsupported target":
				cfg.Routing[2].Target = "REJECT"
			case "mixed case rule target":
				cfg.Routing[3].Target = "Proxy"
			case "mixed case fallback":
				cfg.Routing[len(cfg.Routing)-1].Target = "Proxy"
			case "early match":
				cfg.Routing = append([]Route{{Type: "match", Target: "PROXY"}}, cfg.Routing...)
			}
			if _, err := generate(cfg, patches, lock, inputs, "generator-hash"); err == nil {
				t.Fatal("accepted invalid build")
			}
		})
	}
}

func TestRuleOrderAndExtensions(t *testing.T) {
	cfg, patches, lock, inputs := sampleBuild(t)
	b, err := generate(cfg, patches, lock, inputs, "generator-hash")
	if err != nil {
		t.Fatal(err)
	}
	cases := []Fixture{
		{Name: "personal before AI", Host: "api.kimi.ai", Personal: []string{"DOMAIN-SUFFIX,kimi.ai,PROXY"}, Target: "PROXY", Provider: "personal"},
		{Name: "remote before AI", Host: "api.openai.com", Remote: []RemoteFixture{{Behavior: "domain", Payload: []string{"+.openai.com"}, Target: "DIRECT"}}, Target: "DIRECT", Provider: "remote"},
		{Name: "default fallback", Host: "unlisted.routing-check.net", Target: "PROXY", Provider: "MATCH"},
	}
	if err = checkFixtures(b, cases); err != nil {
		t.Fatal(err)
	}
}

func TestFixtureNetworkAndDestinationPort(t *testing.T) {
	routes := []Route{{Type: "personal"}, {Type: "match", Target: "PROXY"}}
	for _, tc := range []struct {
		name, network string
		port          uint16
		rule          string
		wantProvider  string
	}{
		{"UDP network", "udp", 3478, "NETWORK,UDP,DIRECT", "personal"},
		{"TCP network", "tcp", 3478, "NETWORK,TCP,DIRECT", "personal"},
		{"TCP misses UDP rule", "tcp", 3478, "NETWORK,UDP,DIRECT", "MATCH"},
		{"omitted network defaults to TCP", "", 0, "NETWORK,TCP,DIRECT", "personal"},
		{"destination port", "udp", 3478, "DST-PORT,3478,DIRECT", "personal"},
		{"different destination port", "udp", 3479, "DST-PORT,3478,DIRECT", "MATCH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := Fixture{Network: tc.network, DstPort: tc.port, Personal: []string{tc.rule}}
			_, provider, err := firstMatch(routes, nil, f)
			if err != nil || provider != tc.wantProvider {
				t.Fatalf("first match = %q, %v; want %q", provider, err, tc.wantProvider)
			}
		})
	}
	if _, _, err := firstMatch(routes, nil, Fixture{Network: "icmp"}); err == nil {
		t.Fatal("accepted unsupported fixture network")
	}
}

func TestWrittenBundleRejectsTampering(t *testing.T) {
	cfg, patches, lock, inputs := sampleBuild(t)
	b, err := generate(cfg, patches, lock, inputs, "generator-hash")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "dist")
	if err = writeBundle(dir, b); err != nil {
		t.Fatal(err)
	}
	if _, err = loadBundle(dir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "mrs/ai-cn-domain.mrs"), []byte("bad"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = loadBundle(dir); err == nil {
		t.Fatal("accepted damaged release")
	}
}

func TestInvalidBuildDoesNotReplaceExistingOutput(t *testing.T) {
	cfg, patches, lock, inputs := sampleBuild(t)
	b, err := generate(cfg, patches, lock, inputs, "generator-hash")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "dist")
	if err = writeBundle(dir, b); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "manifest-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	b.Files["mrs/ai-cn-domain.mrs"] = []byte("bad")
	if err = writeBundle(dir, b); err == nil {
		t.Fatal("accepted corrupt build")
	}
	after, err := os.ReadFile(filepath.Join(dir, "manifest-v1.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed build replaced previous output")
	}
}

func TestDownloadRejectsErrorsAndOversizedResponses(t *testing.T) {
	for _, mode := range []string{"valid", "not-found", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "not-found":
					http.Error(w, "missing", http.StatusNotFound)
				case "oversized":
					w.Header().Set("Content-Length", "33554433")
				default:
					_, _ = w.Write([]byte("payload: ['example.com']"))
				}
			}))
			defer s.Close()
			data, err := download(s.Client(), s.URL)
			if mode == "valid" && (err != nil || len(data) == 0) {
				t.Fatalf("%s: %v", mode, err)
			}
			if mode != "valid" && err == nil {
				t.Fatal("accepted invalid download")
			}
		})
	}
}

func TestPublishValidatesBeforeCallingGitHub(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		t.Run(fmtBool(corrupt), func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "generator"), 0755); err != nil {
				t.Fatal(err)
			}
			script, err := os.ReadFile("publish.sh")
			if err != nil {
				t.Fatal(err)
			}
			scriptPath := filepath.Join(root, "generator", "publish.sh")
			if err = os.WriteFile(scriptPath, bytes.ReplaceAll(script, []byte("\r\n"), []byte("\n")), 0644); err != nil {
				t.Fatal(err)
			}
			cfg, patches, lock, inputs := sampleBuild(t)
			cfg.Packages = append(cfg.Packages,
				Package{ID: "app-direct", Behavior: "classical"},
				Package{ID: "app-proxy", Behavior: "classical"},
			)
			patches["app-direct"] = Patch{Add: []string{"PROCESS-NAME,WeType"}}
			patches["app-proxy"] = Patch{Add: []string{"PROCESS-NAME,com.example.ai"}}
			cfg.Routing = append(cfg.Routing[:2], append([]Route{
				{Type: "rule-set", Provider: "app-direct", Target: "DIRECT"},
				{Type: "rule-set", Provider: "app-proxy", Target: "PROXY"},
			}, cfg.Routing[2:]...)...)
			b, err := generate(cfg, patches, lock, inputs, "generator-hash")
			if err != nil {
				t.Fatal(err)
			}
			if err = writeBundle(filepath.Join(root, "dist"), b); err != nil {
				t.Fatal(err)
			}
			if corrupt {
				if err = os.Remove(filepath.Join(root, "dist", "yaml", "app-direct.yaml")); err != nil {
					t.Fatal(err)
				}
			}
			mock := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$GH_TEST_LOG\"\nif [ \"$1\" = api ]; then echo 'gh: Not Found (HTTP 404)' >&2; exit 1; fi\n"
			if err = os.WriteFile(filepath.Join(root, "gh"), []byte(mock), 0755); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(root, "calls")
			cmd := exec.Command("bash", scriptPath)
			cmd.Env = append(os.Environ(), "PATH="+root+string(os.PathListSeparator)+os.Getenv("PATH"), "GH_TEST_LOG="+log, "GITHUB_REPOSITORY=zerovoxxx/AKClash-rules", "GITHUB_SHA=0123456789012345678901234567890123456789")
			output, err := cmd.CombinedOutput()
			calls, _ := os.ReadFile(log)
			if corrupt {
				if err == nil || len(calls) != 0 {
					t.Fatalf("invalid artifact reached GitHub: err=%v calls=%s output=%s", err, calls, output)
				}
			} else {
				if err != nil {
					t.Fatalf("publish: %v %s", err, output)
				}
				text := string(calls)
				if !strings.Contains(text, "dist/manifest-v1.json") || !strings.Contains(text, "dist/routing-v1.json") || !strings.Contains(text, "dist/yaml/app-direct.yaml") || !strings.Contains(text, "dist/yaml/app-proxy.yaml") || strings.Contains(text, "manifest.json") || strings.Contains(text, "manifest-v2.json") {
					t.Fatalf("unexpected publication assets: %s", text)
				}
				create, upload, publish := strings.Index(text, "release create"), strings.Index(text, "release upload"), strings.Index(text, "release edit")
				if create < 0 || upload < create || publish < upload || !strings.Contains(text, "--draft=false --latest") {
					t.Fatalf("wrong publication order: %s", text)
				}
			}
		})
	}
}

func fmtBool(v bool) string {
	if v {
		return "corrupt"
	}
	return "valid"
}

func TestClassicalApplicationPackagesInUnifiedSchemaV1(t *testing.T) {
	cfg, patches, lock, inputs := sampleBuild(t)
	cfg.Packages = append(cfg.Packages,
		Package{ID: "app-direct", Behavior: "classical"},
		Package{ID: "app-proxy", Behavior: "classical"},
	)
	patches["app-direct"] = Patch{Add: []string{"PROCESS-NAME,WeType", "PROCESS-NAME,com.tencent.wetype"}}
	patches["app-proxy"] = Patch{Add: []string{"PROCESS-NAME,com.example.ai"}}
	cfg.Routing = append(cfg.Routing[:2], append([]Route{
		{Type: "rule-set", Provider: "app-direct", Target: "DIRECT"},
		{Type: "rule-set", Provider: "app-proxy", Target: "PROXY"},
	}, cfg.Routing[2:]...)...)

	cfgV2 := cfg
	cfgV2.SchemaVersion = 2
	if _, err := generate(cfgV2, patches, lock, inputs, "generator-hash"); err == nil {
		t.Fatal("unsupported schema_version 2 was accepted")
	}

	b, err := generate(cfg, patches, lock, inputs, "generator-hash")
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"mrs/app-direct.mrs", "mrs/app-proxy.mrs", "routing.json", "routing-v2.json"} {
		if _, exists := b.Files[forbidden]; exists {
			t.Fatalf("unexpected artifact generated: %s", forbidden)
		}
	}
	fixtures := []Fixture{
		{Name: "direct app overseas domain", Process: "WeType", Host: "api.openai.com", Target: "DIRECT", Provider: "app-direct"},
		{Name: "direct app IP-only", Process: "com.tencent.wetype", IP: "8.8.8.8", Target: "DIRECT", Provider: "app-direct"},
		{Name: "direct app personal override", Process: "WeType", Host: "api.openai.com", Personal: []string{"DOMAIN-SUFFIX,openai.com,PROXY"}, Target: "PROXY", Provider: "personal"},
		{Name: "proxy app main domain", Process: "com.example.ai", Host: "api.openai.com", Target: "PROXY", Provider: "app-proxy"},
		{Name: "proxy app third-party domain", Process: "com.example.ai", Host: "api.kimi.ai", Target: "PROXY", Provider: "app-proxy"},
		{Name: "proxy app IP-only", Process: "com.example.ai", IP: "203.0.113.9", Target: "PROXY", Provider: "app-proxy"},
		{Name: "other application", Process: "com.example.other", Host: "api.kimi.ai", Target: "DIRECT", Provider: "ai-cn-domain"},
		{Name: "personal precedence", Process: "com.example.ai", Host: "api.kimi.ai", Personal: []string{"DOMAIN-SUFFIX,kimi.ai,DIRECT"}, Target: "DIRECT", Provider: "personal"},
	}
	if err = checkFixtures(b, fixtures); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "dist")
	if err = writeBundle(dir, b); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"manifest.json", "manifest-v2.json", "routing.json", "routing-v2.json"} {
		if _, err := os.Stat(filepath.Join(dir, forbidden)); !os.IsNotExist(err) {
			t.Fatalf("%s must not be generated", forbidden)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifest-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err = readJSON(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != 1 || manifest.Version != b.Manifest.Version {
		t.Fatal("incompatible manifest version")
	}
	found := map[string]bool{}
	for _, artifact := range manifest.Files {
		if artifact.ID == "app-direct" || artifact.ID == "app-proxy" {
			found[artifact.ID] = true
			if artifact.Behavior != "classical" || artifact.Format != "yaml" {
				t.Fatalf("incorrect application format for %s", artifact.ID)
			}
		}
	}
	if !found["app-direct"] || !found["app-proxy"] {
		t.Fatalf("missing classical application sets: %v", found)
	}
	if _, err = loadBundle(dir); err != nil {
		t.Fatal(err)
	}
}

func TestClassicalPayloadValidation(t *testing.T) {
	entries, err := normalize("classical", []string{"PROCESS-NAME,com.example.ai", "PROCESS-NAME,com.example.ai"})
	if err != nil || len(entries) != 1 {
		t.Fatalf("valid process payload rejected: %v %v", entries, err)
	}
	for _, line := range []string{"PROCESS-NAME,com.example.ai,PROXY", "PROCESS-NAME,", "MATCH,PROXY", "RULE-SET,other", "UNKNOWN,com.example.ai"} {
		if _, err = normalize("classical", []string{line}); err == nil {
			t.Fatalf("invalid classical payload accepted: %s", line)
		}
	}
	if _, err = compileMRS("classical", entries); err == nil {
		t.Fatal("classical MRS accepted")
	}
}

func TestLicenseArtifactsNormalizeLineEndings(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "licenses"), 0755); err != nil {
		t.Fatal(err)
	}
	const canonical = "License notice\nCopyright holder\n"
	var first *Bundle
	for _, input := range []string{canonical, strings.ReplaceAll(canonical, "\n", "\r\n")} {
		name := filepath.Join(dir, "licenses", "NOTICE.md")
		if err := os.WriteFile(name, []byte(input), 0644); err != nil {
			t.Fatal(err)
		}
		bundle := &Bundle{Files: map[string][]byte{}}
		if err := addLicenses(bundle, dir); err != nil {
			t.Fatal(err)
		}
		if string(bundle.Files["licenses/NOTICE.md"]) != canonical {
			t.Fatal("license artifact must use LF")
		}
		if first != nil && (!reflect.DeepEqual(first, bundle) || bundleVersion(first.Manifest) != bundleVersion(bundle.Manifest)) {
			t.Fatal("license line endings changed bundle metadata or version")
		}
		original, err := os.ReadFile(name)
		if err != nil || string(original) != input {
			t.Fatal("license source was modified")
		}
		first = bundle
	}
}

func TestGeneratorFingerprintNormalizesLineEndings(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"main.go": "package main\n", "go.mod": "module test\n", "go.sum": "hash\n"}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	first, err := generatorFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.ReplaceAll(data, "\n", "\r\n")), 0644); err != nil {
			t.Fatal(err)
		}
	}
	second, err := generatorFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("checkout line endings changed the generator identity")
	}
}

func TestServiceCategories(t *testing.T) {
	data, err := os.ReadFile("sources.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err = decodeYAML(data, &cfg); err != nil {
		t.Fatal(err)
	}
	packages := map[string]Package{}
	for _, p := range cfg.Packages {
		packages[p.ID] = p
		if strings.HasPrefix(p.ID, "telegram") {
			t.Fatal("public categories must not use a single application's name")
		}
		if p.ID == "proxy-domain" {
			for _, s := range p.Sources {
				if s == "telegram" {
					t.Fatal("chat source duplicated in generic proxy category")
				}
			}
		}
	}
	if packages["chat-domain"].Behavior != "domain" || packages["chat-ip"].Behavior != "ipcidr" {
		t.Fatal("missing domain/IP chat categories")
	}
	for _, r := range cfg.Routing {
		if packages[r.Provider].Behavior == "ipcidr" && !r.NoResolve {
			t.Errorf("IP provider %s may trigger DNS resolution", r.Provider)
		}
	}
}
