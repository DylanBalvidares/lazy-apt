package apt

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeRunner struct{ outputs map[string]string }

func (f fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	value, ok := f.outputs[key]
	if !ok {
		return nil, errors.New("unexpected command: " + key)
	}
	return []byte(value), nil
}

func TestCatalogListMergesAvailableInstalledAndUpgradable(t *testing.T) {
	runner := fakeRunner{outputs: map[string]string{
		"apt-cache dumpavail": "Package: demo\nVersion: 2.0\nSection: utils\nPriority: optional\nEssential: no\nDescription: Demo package\n A longer description.\n .\n More detail.\nDepends: libc6\nInstalled-Size: 42\n\nPackage: fresh\nVersion: 1.0\nSection: admin\nDescription: Fresh app\n",
		"dpkg-query -W -f=${binary:Package}\\t${db:Status-Abbrev}\\t${Version}\\t${Section}\\t${Priority}\\t${Essential}\\n": "demo\tii \\t1.0\\tutils\\timportant\\tno\\n",
		"apt list --upgradable": "Listing... Done\ndemo/stable 2.0 amd64 [upgradable from: 1.0]\n",
	}}
	// The formatter argument includes literal tab/newline escapes after Go's argument parsing.
	runner.outputs["dpkg-query -W -f=${binary:Package}\t${db:Status-Abbrev}\t${Version}\t${Section}\t${Priority}\t${Essential}\\n"] = "demo\tii \t1.0\tutils\timportant\tno\n"
	catalog := NewCatalog(runner)
	packages, err := catalog.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != 2 {
		t.Fatalf("got %d packages, want 2", len(packages))
	}
	got := packages[0]
	if got.Name != "demo" || !got.Installed || !got.Upgradable {
		t.Fatalf("unexpected merged package: %#v", got)
	}
	if got.InstalledVersion != "1.0" || got.CandidateVersion != "2.0" {
		t.Fatalf("unexpected versions: %#v", got)
	}
	if got.ShortDescription != "Demo package" || !strings.Contains(got.Description, "More detail") {
		t.Fatalf("description was not parsed: %#v", got)
	}
	if got.Priority != "optional" {
		t.Fatalf("candidate priority was not retained: %q", got.Priority)
	}
}

func TestValidPackageName(t *testing.T) {
	for _, name := range []string{"libc6", "foo-bar:amd64", "x11+utils.1"} {
		if !validPackageName(name) {
			t.Errorf("%q should be valid", name)
		}
	}
	for _, name := range []string{"", "--option", "foo bar", "x;rm"} {
		if validPackageName(name) {
			t.Errorf("%q should be invalid", name)
		}
	}
}

func TestCatalogDetailUsesCandidateFromPolicy(t *testing.T) {
	runner := fakeRunner{outputs: map[string]string{
		"apt-cache show demo":   "Package: demo\nVersion: 1.9\nSection: utils\nPriority: optional\nDescription: Summary\n Long description\n",
		"apt-cache policy demo": "demo:\n  Installed: 1.0\n  Candidate: 2.0\n",
	}}
	catalog := NewCatalog(runner)
	pkg, err := catalog.Detail(context.Background(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.CandidateVersion != "2.0" {
		t.Fatalf("candidate version = %q, want 2.0", pkg.CandidateVersion)
	}
	if pkg.ShortDescription != "Summary" || !strings.Contains(pkg.Description, "Long description") {
		t.Fatalf("unexpected description: %#v", pkg)
	}
}
