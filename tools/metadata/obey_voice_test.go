package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func obeyVoiceFixture(version string) (releaseTransport, publicRelease) {
	transport := make(releaseTransport)
	release := publicRelease{Tag: "v" + version, PublishedAt: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)}
	add := func(name string, data []byte) {
		url := obeyVoiceReleaseRoot + release.Tag + "/" + name
		transport[url] = data
		release.Assets = append(release.Assets, releaseAsset{Name: name, URL: url})
	}
	for _, target := range obeyVoiceTargets {
		name := "obey-voice-" + release.Tag + "-" + target.Platform + target.Suffix
		data := []byte("fixture bytes for " + name)
		add(name, data)
		add(name+".sha256", fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(data), name))
	}
	add("obey-voice-app-"+release.Tag+"-macos-arm64.zip", []byte("the desktop app is not a catalog artifact"))
	return transport, release
}

func (r releaseTransport) publishObeyVoice(t *testing.T, release publicRelease) {
	t.Helper()
	raw, err := json.Marshal(release)
	if err != nil {
		t.Fatal(err)
	}
	r["https://api.github.com/repos/Obedience-Corp/obey-voice/releases/tags/"+release.Tag] = raw
}

func TestPrepareObeyVoiceListsVerifiedArchives(t *testing.T) {
	root := catalogFixture(t)
	before, err := readJSONDocument(filepath.Join(root, "obey-marketplace.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"0.8.1", "0.8.2"} {
		transport, release := obeyVoiceFixture(version)
		transport.publishObeyVoice(t, release)
		if err := prepareObeyVoice(t.Context(), root, version, &http.Client{Transport: transport}); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := readJSONDocument(filepath.Join(root, obeyVoiceProduct.Manifest))
	if err != nil {
		t.Fatal(err)
	}
	releases := manifest["releases"].([]any)
	if len(releases) != 2 || manifest["id"] != obeyVoiceID {
		t.Fatalf("manifest = %v", manifest)
	}
	artifacts := releases[1].(map[string]any)["artifacts"].([]any)
	if len(artifacts) != 3 {
		t.Fatalf("artifacts = %v", artifacts)
	}
	for i, value := range artifacts {
		artifact, target := value.(map[string]any), obeyVoiceTargets[i]
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte("fixture bytes for "+artifact["filename"].(string))))
		if artifact["os"] != target.OS || artifact["arch"] != target.Arch || artifact["kind"] != target.Kind || artifact["sha256"] != digest {
			t.Fatalf("artifact %d = %v", i, artifact)
		}
	}
	after, err := readJSONDocument(filepath.Join(root, "obey-marketplace.json"))
	if err != nil {
		t.Fatal(err)
	}
	was, now := before["packages"].([]any), after["packages"].([]any)
	if len(now) != len(was)+1 {
		t.Fatalf("catalog went from %d to %d packages", len(was), len(now))
	}
	for i := range was {
		x, _ := json.Marshal(was[i])
		y, _ := json.Marshal(now[i])
		if !bytes.Equal(x, y) {
			t.Fatalf("another package changed: %s", y)
		}
	}
}

func TestPrepareObeyVoiceRejectsBadReleasesWithoutWrites(t *testing.T) {
	windows := "obey-voice-v0.8.1-windows-amd64.zip"
	url := obeyVoiceReleaseRoot + "v0.8.1/" + windows
	drop := func(release *publicRelease, name string) {
		kept := release.Assets[:0]
		for _, asset := range release.Assets {
			if asset.Name != name {
				kept = append(kept, asset)
			}
		}
		release.Assets = kept
	}
	for name, tc := range map[string]struct {
		change func(releaseTransport, *publicRelease)
		want   string
	}{
		"draft":            {func(_ releaseTransport, r *publicRelease) { r.Draft = true }, "not the published stable release"},
		"missing archive":  {func(_ releaseTransport, r *publicRelease) { drop(r, windows) }, "is missing"},
		"missing checksum": {func(_ releaseTransport, r *publicRelease) { drop(r, windows+".sha256") }, "is missing"},
		"changed bytes":    {func(tr releaseTransport, _ *publicRelease) { tr[url] = []byte("other") }, "checksum mismatch"},
		"checksum for another file": {func(tr releaseTransport, _ *publicRelease) {
			tr[url+".sha256"] = fmt.Appendf(nil, "%x  other.zip\n", sha256.Sum256(nil))
		}, "does not name"},
		"foreign asset": {func(_ releaseTransport, r *publicRelease) { r.Assets[0].URL = "https://example.com/x" }, "unexpected public asset identity"},
	} {
		t.Run(name, func(t *testing.T) {
			root := catalogFixture(t)
			before, err := os.ReadFile(filepath.Join(root, "obey-marketplace.json"))
			if err != nil {
				t.Fatal(err)
			}
			transport, release := obeyVoiceFixture("0.8.1")
			tc.change(transport, &release)
			transport.publishObeyVoice(t, release)
			err = prepareObeyVoice(t.Context(), root, "0.8.1", &http.Client{Transport: transport})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			after, _ := os.ReadFile(filepath.Join(root, "obey-marketplace.json"))
			if _, statErr := os.Stat(filepath.Join(root, obeyVoiceProduct.Manifest)); !os.IsNotExist(statErr) || !bytes.Equal(before, after) {
				t.Fatal("a rejected release changed the catalog")
			}
		})
	}
}
