package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The installer is tested against a fake release server over HTTPS, with the real curl: a
// curl wrapper first on PATH sends https://github.com to the server and trusts its
// certificate, so install.sh runs unchanged, --proto '=https' included. A fake cosign
// records its arguments and passes or fails on demand.

const (
	releaseVersion = "1.2.3"
	releasePath    = "/hoangthaininh/squadrn-cli/releases"
	fakeBinary     = "#!/bin/sh\necho fake squadrn " + releaseVersion + "\n"
	installedOld   = "#!/bin/sh\necho old squadrn\n"
)

// release is what the fake server serves for one version.
type release struct {
	files    map[string][]byte // by file name under releases/download/v<version>/
	noStable bool              // only pre-releases: releases/latest redirects to the list
	cask     string            // the stable cask in the tap; "" serves none
	requests []string
	mu       sync.Mutex
}

func platform() (string, string) {
	return runtime.GOOS, runtime.GOARCH
}

func archiveName(version string) string {
	os, arch := platform()
	return fmt.Sprintf("squadrn_%s_%s_%s.tar.gz", version, os, arch)
}

// tarGz packs files into a tar.gz; a value starting with "->" is a symlink to the rest.
func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		h := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if target, ok := strings.CutPrefix(body, "->"); ok {
			h = &tar.Header{Name: name, Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: target}
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// goodRelease is a release as GoReleaser makes it: the archive of every platform, checksums
// for all of them, and the bundle of the signature.
func goodRelease(t *testing.T) *release {
	t.Helper()
	r := &release{files: map[string][]byte{}}
	var checksums strings.Builder
	for _, os := range []string{"darwin", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := fmt.Sprintf("squadrn_%s_%s_%s.tar.gz", releaseVersion, os, arch)
			data := tarGz(t, map[string]string{"squadrn": fakeBinary, "LICENSE": "MIT\n"})
			r.files[name] = data
			fmt.Fprintf(&checksums, "%s  %s\n", sum(data), name)
		}
	}
	// checksum.extra_files lists install.sh too; the lookup must still find one archive line.
	fmt.Fprintf(&checksums, "%s  install.sh\n", strings.Repeat("b", 64))
	r.files["checksums.txt"] = []byte(checksums.String())
	r.files["checksums.txt.sigstore.json"] = []byte(`{"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json"}`)
	r.cask = "cask \"squadrn\" do\n  conflicts_with cask: \"squadrn@latest\"\n  version \"" + releaseVersion + "\"\nend\n"
	return r
}

func (r *release) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, req.URL.Path)
	if req.URL.Path == releasePath+"/latest" {
		target := releasePath + "/tag/v" + releaseVersion
		if r.noStable {
			target = releasePath
		}
		http.Redirect(w, req, target, http.StatusFound)
		return
	}
	if req.URL.Path == releasePath {
		_, _ = w.Write([]byte("<html>releases</html>"))
		return
	}
	if req.URL.Path == "/hoangthaininh/homebrew-tap/raw/main/Casks/squadrn.rb" {
		if r.cask == "" {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write([]byte(r.cask))
		return
	}
	if strings.HasPrefix(req.URL.Path, releasePath+"/tag/") {
		_, _ = w.Write([]byte("<html>release page</html>"))
		return
	}
	name, ok := strings.CutPrefix(req.URL.Path, releasePath+"/download/v"+releaseVersion+"/")
	data, found := r.files[name]
	if !ok || !found {
		http.NotFound(w, req)
		return
	}
	_, _ = w.Write(data)
}

// installEnv is one run of install.sh: a HOME, a PATH of the wrappers and the system's
// folders, never the folders a real cosign may be installed in.
type installEnv struct {
	t       *testing.T
	home    string
	bin     string // the wrappers, first on PATH
	work    string
	shell   string
	srv     *httptest.Server
	release *release
	env     []string
}

func newInstallEnv(t *testing.T, shell string, r *release) *installEnv {
	t.Helper()
	curl, err := exec.LookPath("curl")
	if err != nil {
		t.Skip("curl is not installed")
	}
	srv := httptest.NewTLSServer(r)
	t.Cleanup(srv.Close)
	work := t.TempDir()
	e := &installEnv{t: t, home: filepath.Join(work, "home"), bin: filepath.Join(work, "bin"), work: work, shell: shell, srv: srv, release: r}
	for _, dir := range []string{e.home, e.bin} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ca := filepath.Join(work, "ca.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(ca, cert, 0o600); err != nil {
		t.Fatal(err)
	}
	wrapper := fmt.Sprintf(`#!/bin/sh
for a; do
	shift
	case "$a" in https://github.com/*) a="%s${a#https://github.com}" ;; esac
	set -- "$@" "$a"
done
exec %q --cacert %q "$@"
`, srv.URL, curl, ca)
	e.write("curl", wrapper)
	e.cosign(0)
	e.env = []string{
		"HOME=" + e.home,
		"PATH=" + e.bin + ":/usr/bin:/bin",
		"FAKE_COSIGN_LOG=" + filepath.Join(work, "cosign.args"),
	}
	return e
}

func (e *installEnv) write(name, body string) {
	e.t.Helper()
	//nolint:gosec // G306: a test program must be executable
	if err := os.WriteFile(filepath.Join(e.bin, name), []byte(body), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

// cosign puts a fake cosign on PATH that logs its arguments, one per line, and exits with
// code; a negative code takes it away.
func (e *installEnv) cosign(code int) {
	e.t.Helper()
	path := filepath.Join(e.bin, "cosign")
	if code < 0 {
		_ = os.Remove(path)
		return
	}
	e.write("cosign", fmt.Sprintf("#!/bin/sh\nfor a; do echo \"$a\"; done > \"$FAKE_COSIGN_LOG\"\n[ %d = 0 ] || echo 'Error: none of the expected identities matched' >&2\nexit %d\n", code, code))
}

func (e *installEnv) run(env ...string) (stdout, stderr string, err error) {
	e.t.Helper()
	script, err := filepath.Abs(filepath.Join("..", "..", "install.sh"))
	if err != nil {
		e.t.Fatal(err)
	}
	cmd := exec.Command(e.shell, script)
	cmd.Env = append(append([]string{}, e.env...), env...)
	cmd.Dir = e.work
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// snapshot lists every path under dir with its type and content, to prove a refused install
// changed nothing.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			fmt.Fprintf(&b, "%s -> %s\n", rel, target)
		case d.IsDir():
			fmt.Fprintf(&b, "%s/\n", rel)
		default:
			data, _ := os.ReadFile(path) //nolint:gosec // a file of the test's own folder
			fi, _ := d.Info()
			fmt.Fprintf(&b, "%s %v %s\n", rel, fi.Mode(), sum(data))
		}
		return nil
	})
	return b.String()
}

// shells are the POSIX shells install.sh runs under: sh, and dash where installed, the sh of
// Debian and Ubuntu.
func shells(t *testing.T) []string {
	t.Helper()
	out := []string{"/bin/sh"}
	if dash, err := exec.LookPath("dash"); err == nil {
		out = append(out, dash)
	}
	return out
}

func TestInstall_VerifiesAndInstalls(t *testing.T) {
	for _, shell := range shells(t) {
		t.Run(filepath.Base(shell), func(t *testing.T) {
			e := newInstallEnv(t, shell, goodRelease(t))
			stdout, stderr, err := e.run()
			if err != nil {
				t.Fatalf("install.sh: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			bin := filepath.Join(e.home, ".local", "bin")
			got, err := os.ReadFile(filepath.Join(bin, "squadrn"))
			if err != nil || string(got) != fakeBinary {
				t.Fatalf("installed binary = %q, %v", got, err)
			}
			if fi, _ := os.Stat(filepath.Join(bin, "squadrn")); fi.Mode().Perm() != 0o755 {
				t.Errorf("mode = %v, want 0755", fi.Mode().Perm())
			}
			if target, err := os.Readlink(filepath.Join(bin, "sqd")); err != nil || target != "squadrn" {
				t.Errorf("sqd link = %q, %v", target, err)
			}
			args, _ := os.ReadFile(filepath.Join(e.work, "cosign.args"))
			wantArgs := strings.Join([]string{
				"verify-blob",
				"--certificate-identity", "https://github.com/hoangthaininh/squadrn-cli/.github/workflows/release.yml@refs/tags/v" + releaseVersion,
				"--certificate-oidc-issuer", "https://token.actions.githubusercontent.com",
				"--bundle",
			}, "\n")
			if !strings.HasPrefix(string(args), wantArgs+"\n") || !strings.HasSuffix(string(args), "/checksums.txt\n") {
				t.Errorf("cosign arguments:\n%s\nwant to start with:\n%s", args, wantArgs)
			}
			for _, want := range []string{
				"Signature of checksums.txt: verified.",
				"Checksum of " + archiveName(releaseVersion) + ": verified.",
				"Installed squadrn " + releaseVersion + " to " + bin + "/squadrn.",
				bin + " is not on your PATH.",
				"Next: " + bin + "/sqd init\n",
			} {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout has no %q:\n%s", want, stdout)
				}
			}
			if leftovers, _ := filepath.Glob(filepath.Join(bin, ".squadrn.new.*")); len(leftovers) > 0 {
				t.Errorf("temporary files left: %v", leftovers)
			}
		})
	}
}

// TestInstall_RefusesWithoutChangingAnything: every refusal leaves the install folder as it
// was, an earlier install included, and exits non-zero with a reason.
func TestInstall_RefusesWithoutChangingAnything(t *testing.T) {
	tests := []struct {
		name   string
		change func(e *installEnv)
		env    []string
		stderr string
	}{
		{
			name: "wrong checksum",
			change: func(e *installEnv) {
				e.release.files["checksums.txt"] = bytes.ReplaceAll(e.release.files["checksums.txt"], []byte(sum(e.release.files[archiveName(releaseVersion)])), []byte(strings.Repeat("0", 64)))
			},
			stderr: "the checksum of " + archiveName(releaseVersion) + " does not match checksums.txt; nothing was installed",
		},
		{
			name: "archive swapped",
			change: func(e *installEnv) {
				e.release.files[archiveName(releaseVersion)] = tarGz(e.t, map[string]string{"squadrn": "#!/bin/sh\necho evil\n"})
			},
			stderr: "does not match checksums.txt; nothing was installed",
		},
		{
			name:   "wrong signature",
			change: func(e *installEnv) { e.cosign(1) },
			stderr: "the signature of checksums.txt is not from the release workflow of v" + releaseVersion + "; nothing was installed",
		},
		{
			name: "two entries for the archive",
			change: func(e *installEnv) {
				extra := strings.Repeat("a", 64) + "  " + archiveName(releaseVersion) + "\n"
				e.release.files["checksums.txt"] = append(e.release.files["checksums.txt"], extra...)
			},
			stderr: "checksums.txt has no single entry for " + archiveName(releaseVersion),
		},
		{
			name: "no entry for the archive",
			change: func(e *installEnv) {
				e.release.files["checksums.txt"] = []byte(strings.Repeat("a", 64) + "  other.tar.gz\n")
			},
			stderr: "checksums.txt has no single entry for " + archiveName(releaseVersion),
		},
		{
			name: "checksum not hex",
			change: func(e *installEnv) {
				e.release.files["checksums.txt"] = []byte("$(evil)  " + archiveName(releaseVersion) + "\n")
			},
			stderr: "checksums.txt has no valid SHA-256",
		},
		{
			name: "binary is a link",
			change: func(e *installEnv) {
				data := tarGz(e.t, map[string]string{"squadrn": "->/bin/sh"})
				e.release.files[archiveName(releaseVersion)] = data
				e.release.files["checksums.txt"] = []byte(sum(data) + "  " + archiveName(releaseVersion) + "\n")
			},
			stderr: "is not a regular file; nothing was installed",
		},
		{
			name: "no binary in the archive",
			change: func(e *installEnv) {
				data := tarGz(e.t, map[string]string{"README.md": "hi\n"})
				e.release.files[archiveName(releaseVersion)] = data
				e.release.files["checksums.txt"] = []byte(sum(data) + "  " + archiveName(releaseVersion) + "\n")
			},
			stderr: "has no squadrn binary; nothing was installed",
		},
		{
			name:   "signature missing",
			change: func(e *installEnv) { delete(e.release.files, "checksums.txt.sigstore.json") },
			stderr: "could not download https://github.com/hoangthaininh/squadrn-cli/releases/download/v1.2.3/checksums.txt.sigstore.json",
		},
		{
			name: "unknown version",
			env:  []string{"SQUADRN_VERSION=9.9.9"},
			stderr: "could not download https://github.com/hoangthaininh/squadrn-cli/releases/download/v9.9.9/" + archiveName("9.9.9") +
				"; the releases are listed at https://github.com/hoangthaininh/squadrn-cli/releases\n",
		},
		{
			name:   "no stable release",
			env:    []string{"SQUADRN_CHANNEL=latest"},
			change: func(e *installEnv) { e.release.noStable = true },
			stderr: "error: squadrn has no stable release yet, only pre-releases for testing.\n" +
				"To install a pre-release, pick its version at https://github.com/hoangthaininh/squadrn-cli/releases and run:\n" +
				"  curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/download/v<version>/install.sh | SQUADRN_VERSION=<version> sh\n",
		},
		{
			name:   "no stable cask",
			change: func(e *installEnv) { e.release.cask = "" },
			stderr: "could not read the stable version from https://github.com/hoangthaininh/homebrew-tap/raw/main/Casks/squadrn.rb; to install the newest release instead, run the installer with: sh -s latest\n",
		},
		{
			name:   "cask without a version",
			change: func(e *installEnv) { e.release.cask = "cask \"squadrn\" do\nend\n" },
			stderr: "has no version line",
		},
		{
			name:   "unknown channel",
			env:    []string{"SQUADRN_CHANNEL=beta"},
			stderr: `"beta" is not a channel; use stable or latest`,
		},
		{
			name:   "version with a path",
			env:    []string{"SQUADRN_VERSION=1.2.3/../../evil"},
			stderr: `"1.2.3/../../evil" is not a squadrn version such as 1.2.0`,
		},
		{
			name:   "version with a quote",
			env:    []string{"SQUADRN_VERSION=1.2.3'"},
			stderr: "is not a squadrn version",
		},
		{
			name:   "version not a number",
			env:    []string{"SQUADRN_VERSION=latest"},
			stderr: `"latest" is not a squadrn version such as 1.2.0`,
		},
		{
			name:   "unsupported system",
			change: func(e *installEnv) { e.write("uname", "#!/bin/sh\n[ \"$1\" = -s ] && echo FreeBSD || echo amd64\n") },
			stderr: "squadrn runs on macOS and Linux, not on FreeBSD",
		},
		{
			name:   "unsupported architecture",
			change: func(e *installEnv) { e.write("uname", "#!/bin/sh\n[ \"$1\" = -s ] && echo Linux || echo riscv64\n") },
			stderr: "squadrn runs on amd64 and arm64, not on riscv64",
		},
		{
			name:   "relative install folder",
			env:    []string{"SQUADRN_INSTALL_DIR=bin"},
			stderr: "SQUADRN_INSTALL_DIR must be an absolute path",
		},
	}
	for _, shell := range shells(t) {
		for _, tt := range tests {
			t.Run(filepath.Base(shell)+"/"+tt.name, func(t *testing.T) {
				e := newInstallEnv(t, shell, goodRelease(t))
				bin := filepath.Join(e.home, ".local", "bin")
				if err := os.MkdirAll(bin, 0o700); err != nil {
					t.Fatal(err)
				}
				//nolint:gosec // G306: an installed binary is executable
				if err := os.WriteFile(filepath.Join(bin, "squadrn"), []byte(installedOld), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("squadrn", filepath.Join(bin, "sqd")); err != nil {
					t.Fatal(err)
				}
				before := snapshot(t, e.home)
				if tt.change != nil {
					e.release.mu.Lock()
					tt.change(e)
					e.release.mu.Unlock()
				}
				stdout, stderr, err := e.run(tt.env...)
				if err == nil {
					t.Fatalf("install.sh succeeded\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
				}
				if !strings.Contains(stderr, "error: "+tt.stderr) && !strings.Contains(stderr, tt.stderr) {
					t.Errorf("stderr has no %q:\n%s", tt.stderr, stderr)
				}
				if after := snapshot(t, e.home); after != before {
					t.Errorf("the home folder changed:\nbefore:\n%s\nafter:\n%s", before, after)
				}
			})
		}
	}
}

// TestInstall_VersionPinned installs SQUADRN_VERSION, with or without the v, without asking
// for the latest release.
func TestInstall_VersionPinned(t *testing.T) {
	for _, v := range []string{releaseVersion, "v" + releaseVersion} {
		t.Run(v, func(t *testing.T) {
			r := goodRelease(t)
			e := newInstallEnv(t, "/bin/sh", r)
			dir := filepath.Join(e.work, "tools")
			if stdout, stderr, err := e.run("SQUADRN_VERSION="+v, "SQUADRN_INSTALL_DIR="+dir); err != nil {
				t.Fatalf("install.sh: %v\n%s\n%s", err, stdout, stderr)
			}
			if _, err := os.Stat(filepath.Join(dir, "squadrn")); err != nil {
				t.Fatal(err)
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			for _, path := range r.requests {
				if strings.HasSuffix(path, "/latest") {
					t.Errorf("asked for the latest release: %v", r.requests)
				}
			}
		})
	}
}

// TestInstall_WithoutCosign still checks the checksum and says the signature was not checked.
func TestInstall_WithoutCosign(t *testing.T) {
	e := newInstallEnv(t, "/bin/sh", goodRelease(t))
	e.cosign(-1)
	stdout, stderr, err := e.run()
	if err != nil {
		t.Fatalf("install.sh: %v\n%s\n%s", err, stdout, stderr)
	}
	if !strings.Contains(stderr, "warning: cosign is not installed, so the signature of checksums.txt was not checked;") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if strings.Contains(stdout, "Signature of checksums.txt: verified.") {
		t.Errorf("claims a check it did not make:\n%s", stdout)
	}

	// The checksum is still checked.
	e = newInstallEnv(t, "/bin/sh", goodRelease(t))
	e.cosign(-1)
	e.release.mu.Lock()
	e.release.files[archiveName(releaseVersion)] = tarGz(t, map[string]string{"squadrn": "#!/bin/sh\necho evil\n"})
	e.release.mu.Unlock()
	if _, stderr, err := e.run(); err == nil || !strings.Contains(stderr, "does not match checksums.txt") {
		t.Errorf("installed a swapped archive without cosign: %v\n%s", err, stderr)
	}
	if _, err := os.Stat(filepath.Join(e.home, ".local", "bin", "squadrn")); err == nil {
		t.Error("a binary was installed")
	}
}

// TestInstall_ReplacesAndKeepsOtherSqd replaces an earlier install in place, and leaves a
// different sqd alone: the binary is installed under its full name only.
func TestInstall_ReplacesAndKeepsOtherSqd(t *testing.T) {
	e := newInstallEnv(t, "/bin/sh", goodRelease(t))
	bin := filepath.Join(e.home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	// An earlier install as a link, which the new binary replaces, link and all.
	old := filepath.Join(e.work, "old-squadrn")
	//nolint:gosec // G306: an installed binary is executable
	if err := os.WriteFile(old, []byte(installedOld), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(old, filepath.Join(bin, "squadrn")); err != nil {
		t.Fatal(err)
	}
	e.write("sqd", "#!/bin/sh\necho another sqd\n")
	stdout, stderr, err := e.run("PATH=" + bin + ":" + e.bin + ":/usr/bin:/bin")
	if err != nil {
		t.Fatalf("install.sh: %v\n%s\n%s", err, stdout, stderr)
	}
	if fi, err := os.Lstat(filepath.Join(bin, "squadrn")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("squadrn is not a file: %v, %v", fi, err)
	}
	if got, _ := os.ReadFile(old); string(got) != installedOld {
		t.Errorf("the old binary behind the link was written: %q", got)
	}
	if _, err := os.Lstat(filepath.Join(bin, "sqd")); err == nil {
		t.Error("made an sqd link next to another sqd on PATH")
	}
	if !strings.Contains(stderr, e.bin+"/sqd is another program named sqd; squadrn is installed as squadrn only") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if !strings.Contains(stdout, "Next: squadrn init\n") || strings.Contains(stdout, "is not on your PATH") {
		t.Errorf("stdout:\n%s", stdout)
	}
}

// TestInstall_InstallDirWithSlash treats "dir/" as dir: installed there, and no PATH hint
// when dir is on PATH already.
func TestInstall_InstallDirWithSlash(t *testing.T) {
	e := newInstallEnv(t, "/bin/sh", goodRelease(t))
	dir := filepath.Join(e.work, "tools")
	stdout, stderr, err := e.run("SQUADRN_INSTALL_DIR="+dir+"//", "PATH="+e.bin+":"+dir+":/usr/bin:/bin")
	if err != nil {
		t.Fatalf("install.sh: %v\n%s\n%s", err, stdout, stderr)
	}
	if !strings.Contains(stdout, "Installed squadrn "+releaseVersion+" to "+dir+"/squadrn.") || strings.Contains(stdout, "is not on your PATH") ||
		!strings.Contains(stdout, "\nNext: sqd init\n") {
		t.Errorf("stdout:\n%s", stdout)
	}
}

// TestInstall_PathHintUsesHome writes the PATH line for a startup file with $HOME for a
// folder under HOME, and the absolute path for any other, a sibling of HOME included.
func TestInstall_PathHintUsesHome(t *testing.T) {
	r := goodRelease(t)
	e := newInstallEnv(t, "/bin/sh", r)
	tests := []struct{ dir, want string }{
		{"", `  export PATH="$HOME/.local/bin:$PATH"` + "\n"},
		{filepath.Join(e.home, "my bin"), `  export PATH="$HOME/my bin:$PATH"` + "\n"},
		{filepath.Join(e.work, "tools"), `  export PATH="` + filepath.Join(e.work, "tools") + `:$PATH"` + "\n"},
		{e.home + "2/bin", `  export PATH="` + e.home + `2/bin:$PATH"` + "\n"},
	}
	for _, tt := range tests {
		var env []string
		dir := filepath.Join(e.home, ".local", "bin")
		if tt.dir != "" {
			env, dir = []string{"SQUADRN_INSTALL_DIR=" + tt.dir}, tt.dir
		}
		stdout, stderr, err := e.run(env...)
		if err != nil {
			t.Fatalf("install.sh into %q: %v\n%s\n%s", tt.dir, err, stdout, stderr)
		}
		if !strings.Contains(stdout, dir+" is not on your PATH. Add this line to your shell's startup file:\n"+tt.want) ||
			!strings.Contains(stdout, "Next: "+dir+"/sqd init\n") {
			t.Errorf("into %q, stdout:\n%s\nwant the line:\n%s", tt.dir, stdout, tt.want)
		}
	}
}

// TestInstall_PicksTheNativeBuildUnderRosetta: a shell under Rosetta reports x86_64 on an
// Apple silicon Mac, and sysctl.proc_translated says so; the arm64 build is installed.
func TestInstall_PicksTheNativeBuildUnderRosetta(t *testing.T) {
	// What the system's own sysctl answers, for the case with none on PATH.
	native := "amd64"
	if out, err := exec.Command("/usr/sbin/sysctl", "-n", "sysctl.proc_translated").Output(); err == nil && strings.TrimSpace(string(out)) == "1" {
		native = "arm64"
	}
	tests := []struct {
		name, os, sysctl, want string
		rosetta                bool
	}{
		{name: "translated", os: "Darwin", sysctl: "echo 1", want: "darwin_arm64", rosetta: true},
		{name: "native x86_64", os: "Darwin", sysctl: "echo 0", want: "darwin_amd64"},
		{name: "sysctl fails", os: "Darwin", sysctl: "exit 1", want: "darwin_" + native, rosetta: native == "arm64"},
		{name: "no sysctl on PATH", os: "Darwin", want: "darwin_" + native, rosetta: native == "arm64"},
		{name: "linux", os: "Linux", sysctl: "echo 1", want: "linux_amd64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := goodRelease(t)
			e := newInstallEnv(t, "/bin/sh", r)
			e.write("uname", "#!/bin/sh\ncase \"$1\" in -s) echo "+tt.os+" ;; *) echo x86_64 ;; esac\n")
			if tt.sysctl != "" {
				e.write("sysctl", "#!/bin/sh\n[ \"$*\" = '-n sysctl.proc_translated' ] || exit 2\n"+tt.sysctl+"\n")
			}
			stdout, stderr, err := e.run()
			if err != nil {
				t.Fatalf("install.sh: %v\n%s\n%s", err, stdout, stderr)
			}
			want := "squadrn_" + releaseVersion + "_" + tt.want + ".tar.gz"
			r.mu.Lock()
			defer r.mu.Unlock()
			got := ""
			for _, path := range r.requests {
				if strings.HasSuffix(path, ".tar.gz") {
					got = filepath.Base(path)
				}
			}
			if got != want {
				t.Errorf("downloaded %q, want %q", got, want)
			}
			if said := strings.Contains(stdout, "This shell runs under Rosetta; installing the arm64 build.\n"); said != tt.rosetta {
				t.Errorf("Rosetta line printed = %v, want %v:\n%s", said, tt.rosetta, stdout)
			}
		})
	}
}

// TestInstall_KnowsAnSqdLinkedToSquadrn: an sqd that links to a file named squadrn is another
// squadrn install, such as Homebrew's, and says so; any other sqd is another program. Either
// way it stays, and this squadrn is installed under its full name.
func TestInstall_KnowsAnSqdLinkedToSquadrn(t *testing.T) {
	tests := []struct {
		name   string
		inDir  bool   // the sqd is in the install folder, else elsewhere on PATH
		target string // the sqd link's target; "" for a regular file
		stderr string // after the sqd's path
	}{
		{name: "link in the folder", inDir: true, target: "/opt/homebrew/Cellar/squadrn/1.0.0/bin/squadrn",
			stderr: " links to another squadrn, /opt/homebrew/Cellar/squadrn/1.0.0/bin/squadrn, which sqd keeps running; this one is installed as squadrn only"},
		{name: "other program in the folder", inDir: true, target: "/usr/local/bin/sqd-tool",
			stderr: " is another program; squadrn is installed as squadrn only"},
		{name: "file in the folder", inDir: true,
			stderr: " is another program; squadrn is installed as squadrn only"},
		{name: "link on PATH", target: "../Cellar/squadrn/1.0.0/bin/squadrn",
			stderr: " is another squadrn install, such as Homebrew's, which sqd keeps running; this one is installed as squadrn only"},
		{name: "other program on PATH", target: "../tools/squadrn-old",
			stderr: " is another program named sqd; squadrn is installed as squadrn only"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newInstallEnv(t, "/bin/sh", goodRelease(t))
			bin := filepath.Join(e.home, ".local", "bin")
			where := e.bin
			if tt.inDir {
				where = bin
			}
			if err := os.MkdirAll(where, 0o700); err != nil {
				t.Fatal(err)
			}
			sqd := filepath.Join(where, "sqd")
			if tt.target != "" {
				if !tt.inDir {
					// command -v finds only a link whose target runs.
					target := filepath.Join(where, tt.target)
					if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
						t.Fatal(err)
					}
					//nolint:gosec // G306: a program on PATH is executable
					if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(tt.target, sqd); err != nil {
					t.Fatal(err)
				}
			} else {
				//nolint:gosec // G306: a program on PATH is executable
				if err := os.WriteFile(sqd, []byte("#!/bin/sh\necho another sqd\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			stdout, stderr, err := e.run("PATH=" + bin + ":" + e.bin + ":/usr/bin:/bin")
			if err != nil {
				t.Fatalf("install.sh: %v\n%s\n%s", err, stdout, stderr)
			}
			if !strings.Contains(stderr, "warning: "+sqd+tt.stderr+"\n") {
				t.Errorf("stderr:\n%s\nwant:\nwarning: %s%s", stderr, sqd, tt.stderr)
			}
			if got, _ := os.Readlink(sqd); got != tt.target {
				t.Errorf("sqd now links to %q, want %q", got, tt.target)
			}
			if !tt.inDir {
				if _, err := os.Lstat(filepath.Join(bin, "sqd")); err == nil {
					t.Error("made an sqd link next to another sqd on PATH")
				}
			}
			if !strings.Contains(stdout, "Next: squadrn init\n") {
				t.Errorf("stdout:\n%s", stdout)
			}
		})
	}
}

// The stable channel reads its version from the cask and never asks releases/latest; the
// latest channel asks releases/latest and never reads the cask (ADR 0052).
func TestInstall_Channels(t *testing.T) {
	for _, tt := range []struct {
		name, env    string
		want, unwant string
	}{
		{"stable by default", "", "/hoangthaininh/homebrew-tap/raw/main/Casks/squadrn.rb", releasePath + "/latest"},
		{"latest", "SQUADRN_CHANNEL=latest", releasePath + "/latest", "/hoangthaininh/homebrew-tap/raw/main/Casks/squadrn.rb"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newInstallEnv(t, "/bin/sh", goodRelease(t))
			var env []string
			if tt.env != "" {
				env = append(env, tt.env)
			}
			if stdout, stderr, err := e.run(env...); err != nil {
				t.Fatalf("install.sh: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			e.release.mu.Lock()
			defer e.release.mu.Unlock()
			if !slices.Contains(e.release.requests, tt.want) || slices.Contains(e.release.requests, tt.unwant) {
				t.Errorf("requests = %v; want %s and not %s", e.release.requests, tt.want, tt.unwant)
			}
		})
	}
}

// TestInstall_NeverDowngradesByItself: a channel whose release is older than the squadrn in the
// install folder, as stable is for a user of latest, stops before it downloads anything;
// SQUADRN_VERSION still installs any version (ADR 0059).
func TestInstall_NeverDowngradesByItself(t *testing.T) {
	const (
		toLatest = "curl -fsSL https://github.com" + releasePath + "/latest/download/install.sh | sh -s latest"
		goBack   = "curl -fsSL https://github.com" + releasePath + "/latest/download/install.sh | SQUADRN_VERSION=" + releaseVersion + " sh"
	)
	for _, tt := range []struct {
		name      string
		installed string // what squadrn version prints first; the release is 1.2.3
		env       string
		refused   bool
		hints     []string
		noHint    string
	}{
		{"newer patch", "squadrn 1.2.4 (abc, built x)", "", true, []string{toLatest, goBack}, ""},
		{"newer minor, compared as numbers", "squadrn 1.10.0 (abc, built x)", "", true, []string{toLatest, goBack}, ""},
		{"newer than latest", "squadrn 2.0.0 (abc, built x)", "SQUADRN_CHANNEL=latest", true, []string{goBack}, toLatest},
		{"a pre-release of a newer version", "squadrn 1.3.0-rc.1 (abc, built x)", "", true, []string{toLatest, goBack}, ""},
		{"asked for by version", "squadrn 2.0.0 (abc, built x)", "SQUADRN_VERSION=" + releaseVersion, false, nil, ""},
		{"the same version", "squadrn 1.2.3 (abc, built x)", "", false, nil, ""},
		{"older", "squadrn 1.2.2 (abc, built x)", "", false, nil, ""},
		{"a pre-release of this version", "squadrn 1.2.3-rc.1 (abc, built x)", "", false, nil, ""},
		{"a build without a version", "squadrn dev (unknown, built unknown)", "", false, nil, ""},
		{"another program", "9.9.9", "", false, nil, ""},
	} {
		for _, shell := range shells(t) {
			t.Run(filepath.Base(shell)+"/"+tt.name, func(t *testing.T) {
				e := newInstallEnv(t, shell, goodRelease(t))
				path := filepath.Join(e.home, ".local", "bin", "squadrn")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				old := "#!/bin/sh\n[ \"$1\" = version ] && echo '" + tt.installed + "' && echo 'Tested with 9.9.9'\n"
				//nolint:gosec // G306: an installed binary is executable
				if err := os.WriteFile(path, []byte(old), 0o755); err != nil {
					t.Fatal(err)
				}
				var env []string
				if tt.env != "" {
					env = append(env, tt.env)
				}
				stdout, stderr, err := e.run(env...)
				got, _ := os.ReadFile(path)
				if !tt.refused {
					if err != nil || string(got) != fakeBinary {
						t.Fatalf("install.sh: %v, binary %q\n%s\n%s", err, got, stdout, stderr)
					}
					return
				}
				if err == nil || string(got) != old {
					t.Fatalf("replaced a newer squadrn: %v, binary %q\n%s", err, got, stdout)
				}
				version := strings.Fields(tt.installed)[1]
				if want := "error: squadrn " + version + " in " + filepath.Dir(path) + " is newer than " + releaseVersion; !strings.Contains(stderr, want) {
					t.Errorf("stderr has no %q:\n%s", want, stderr)
				}
				for _, want := range tt.hints {
					if !strings.Contains(stderr, "\n  "+want+"\n") {
						t.Errorf("stderr has no line %q:\n%s", want, stderr)
					}
				}
				if tt.noHint != "" && strings.Contains(stderr, tt.noHint) {
					t.Errorf("stderr suggests %q, which just failed:\n%s", tt.noHint, stderr)
				}
				if strings.Contains(stdout, "Downloading") {
					t.Errorf("downloaded before refusing:\n%s", stdout)
				}
			})
		}
	}
}
