package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

const (
	obeyVoiceID          = "obedience-corp/obey-voice"
	obeyVoiceReleaseRoot = "https://github.com/Obedience-Corp/obey-voice/releases/download/"
)

var obeyVoiceProduct = staticProduct{
	ID: obeyVoiceID, Name: "Obey Voice",
	Summary:  "Local-first voice and text agent for the terminal.",
	Manifest: "packages/obedience-corp/obey-voice/obey-package.json",
}

// The Windows archive is a zip, which installers extract by OS from a suite-archive.
var obeyVoiceTargets = []struct{ Platform, Suffix, OS, Arch, Kind string }{
	{"macos-arm64", ".tar.gz", "darwin", "arm64", "tar.gz"},
	{"linux-amd64", ".tar.gz", "linux", "amd64", "tar.gz"},
	{"windows-amd64", ".zip", "windows", "amd64", "suite-archive"},
}

// prepareObeyVoice writes only after every public archive matches its published
// checksum. It neither signs nor publishes.
func prepareObeyVoice(ctx context.Context, root, version string, client *http.Client) error {
	if !stableVersion.MatchString(version) {
		return fmt.Errorf("Obey Voice version must be an unprefixed stable X.Y.Z")
	}
	tag := "v" + version
	raw, err := publicBytes(ctx, client, "https://api.github.com/repos/Obedience-Corp/obey-voice/releases/tags/"+tag, 1<<20)
	if err != nil {
		return fmt.Errorf("read published %s first; catalog unchanged: %w", tag, err)
	}
	var release publicRelease
	if err := json.Unmarshal(raw, &release); err != nil {
		return fmt.Errorf("decode public release: %w", err)
	}
	if release.Tag != tag || release.Draft || release.Prerelease || release.PublishedAt.IsZero() {
		return fmt.Errorf("%s is not the published stable release; catalog unchanged", tag)
	}
	assets := make(map[string]string)
	for _, asset := range release.Assets {
		if asset.URL != obeyVoiceReleaseRoot+tag+"/"+asset.Name || filepath.Base(asset.Name) != asset.Name {
			return fmt.Errorf("unexpected public asset identity %q; catalog unchanged", asset.Name)
		}
		assets[asset.Name] = asset.URL
	}
	stream := streamingClient(client)
	artifacts := make([]any, 0, len(obeyVoiceTargets))
	for _, target := range obeyVoiceTargets {
		name := "obey-voice-" + tag + "-" + target.Platform + target.Suffix
		if assets[name] == "" || assets[name+".sha256"] == "" {
			return fmt.Errorf("published %s or its checksum is missing; catalog unchanged", name)
		}
		sumRaw, err := publicBytes(ctx, client, assets[name+".sha256"], 4096)
		if err != nil {
			return err
		}
		sums, err := parseReleaseChecksums(sumRaw)
		if err != nil {
			return err
		}
		if len(sums) != 1 || sums[name] == "" {
			return fmt.Errorf("%s.sha256 does not name %s; catalog unchanged", name, name)
		}
		downloadCtx, cancel := context.WithTimeout(ctx, festivalAppArtifactTTL)
		err = verifyPublicArtifact(downloadCtx, stream, assets[name], sums[name])
		cancel()
		if err != nil {
			return fmt.Errorf("verify %s: %w; catalog unchanged", name, err)
		}
		artifacts = append(artifacts, map[string]any{
			"kind": target.Kind, "os": target.OS, "arch": target.Arch,
			"url": assets[name], "filename": name, "sha256": sums[name],
		})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeProductDocuments(root, obeyVoiceProduct, map[string]any{
		"version": version, "channel": "stable", "published_at": release.PublishedAt.UTC().Format(time.RFC3339),
		"compatibility": map[string]any{"os": []string{"darwin", "linux", "windows"}, "arch": []string{"amd64", "arm64"}},
		"dependencies":  []any{}, "artifacts": artifacts,
		"install": map[string]any{"entries": []any{map[string]any{
			"kind": "binary", "source": "obey-voice", "executable_name": "obey-voice",
		}}},
	})
}
