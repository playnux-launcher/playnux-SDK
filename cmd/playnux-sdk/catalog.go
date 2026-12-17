package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type catalogManifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

type catalogEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Version     string `json:"version"`
	DownloadURL string `json:"downloadUrl"`
	SHA256      string `json:"sha256"`
	Repository  string `json:"repository"`
	Description string `json:"description,omitempty"`
	ReadmeURL   string `json:"readmeUrl"`
	Homepage    string `json:"homepage"`
	Updated     string `json:"updated"`
}

var sha256HexPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func catalog(args []string) error {
	set := flag.NewFlagSet("catalog", flag.ContinueOnError)
	projectArg := set.String("project", ".", "path to the developer's own repository")
	pkgFilter := set.String("pkg", "", "only output the entry for this package ID")
	repoArg := set.String("repo", "", "GitHub repository owner/repo (defaults to git origin remote)")
	if err := set.Parse(args); err != nil {
		return err
	}
	project, err := filepath.Abs(*projectArg)
	if err != nil {
		return err
	}
	repo := strings.TrimSpace(*repoArg)
	if repo == "" {
		repo, err = detectGitHubRepo(project)
		if err != nil {
			return err
		}
	}
	if !strings.Contains(repo, "/") || strings.ContainsAny(repo, " \t\n") {
		return fmt.Errorf("invalid GitHub repository %q; expected owner/repo", repo)
	}
	branch := detectBranch(project)
	packages, err := findReleasePackages(project)
	if err != nil {
		return err
	}
	if len(packages) == 0 {
		return errors.New("no plugin.json packages found")
	}
	baseURL := strings.TrimRight(os.Getenv("PLAYNUX_CATALOG_RELEASE_BASE"), "/")
	if baseURL == "" {
		baseURL = "https://github.com/" + repo + "/releases/download"
	}
	client := &http.Client{Timeout: 15 * time.Second}
	today := time.Now().UTC().Format("2006-01-02")
	var entries []catalogEntry
	for _, manifestPath := range packages {
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			return err
		}
		var m catalogManifest
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("%s: invalid JSON: %w", manifestPath, err)
		}
		if *pkgFilter != "" && m.ID != *pkgFilter {
			continue
		}
		pkgDir := filepath.Dir(manifestPath)
		relDir, _ := filepath.Rel(project, pkgDir)
		relDir = filepath.ToSlash(relDir)
		tag := m.ID + "-v" + m.Version
		archive := fmt.Sprintf("%s-%s.zip", m.ID, m.Version)
		downloadURL := fmt.Sprintf("%s/%s/%s", baseURL, tag, archive)
		sum, err := fetchReleaseSHA256(client, downloadURL+".sha256")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not fetch %s.sha256 for %s %s (%v). Push to main and wait for the GitHub Release first.\n", archive, m.ID, m.Version, err)
		}
		entries = append(entries, catalogEntry{
			ID:          m.ID,
			Name:        m.Name,
			Category:    catalogCategory(m.Kind),
			Version:     m.Version,
			DownloadURL: fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, tag, archive),
			SHA256:      sum,
			Repository:  repo,
			Description: strings.TrimSpace(m.Description),
			ReadmeURL:   fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/README.md", repo, branch, relDir),
			Homepage:    fmt.Sprintf("https://github.com/%s", repo),
			Updated:     today,
		})
	}
	if *pkgFilter != "" && len(entries) == 0 {
		return fmt.Errorf("package %q not found", *pkgFilter)
	}
	out, _ := json.MarshalIndent(entries, "", "  ")
	fmt.Println(string(out))
	fmt.Fprintln(os.Stderr, "Copy the entry above into Playnux-catalog/registry.json (the catalog maintainer adds signature on PR merge).")
	return nil
}

func catalogCategory(kind string) string {
	switch kind {
	case "store", "metadata", "theme":
		return kind
	default:
		return "misc"
	}
}

func detectGitHubRepo(project string) (string, error) {
	out, err := runGit(project, "remote", "get-url", "origin")
	if err != nil || out == "" {
		return "", errors.New("could not read git origin remote; pass --repo owner/repo")
	}
	repo := parseGitHubRepo(out)
	if repo == "" {
		return "", fmt.Errorf("origin remote %q is not a GitHub URL; pass --repo owner/repo", out)
	}
	return repo, nil
}

func parseGitHubRepo(remote string) string {
	remote = strings.TrimSpace(remote)
	remote = strings.TrimSuffix(remote, "/")
	remote = strings.TrimSuffix(remote, ".git")
	for _, prefix := range []string{"https://github.com/", "http://github.com/", "ssh://git@github.com/", "git@github.com:"} {
		if strings.HasPrefix(remote, prefix) {
			path := strings.TrimPrefix(remote, prefix)
			parts := strings.Split(path, "/")
			if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
				return parts[0] + "/" + parts[1]
			}
		}
	}
	return ""
}

func detectBranch(project string) string {
	out, err := runGit(project, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || out == "" || out == "HEAD" {
		return "main"
	}
	return out
}

func fetchReleaseSHA256(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(body))
	if len(fields) == 0 {
		return "", errors.New("empty sha256 file")
	}
	sum := strings.ToLower(fields[0])
	if !sha256HexPattern.MatchString(sum) {
		return "", fmt.Errorf("invalid sha256 %q", fields[0])
	}
	return sum, nil
}
