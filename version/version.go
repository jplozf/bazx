package version

// ****************************************************************************
// IMPORTS
// ****************************************************************************
import (
	"fmt"
	"io/ioutil"
	"net/http"
	"strings"
)

// ****************************************************************************
// CONSTANTS
// ****************************************************************************
// MajorVersion is a constant that holds the major version number.
const MajorVersion string = "0"

// GitURL is a constant that holds the URL of the git repository.
const GitURL string = "github.com/jplozf/bazx"

// ****************************************************************************
// VARIABLES
// ****************************************************************************
// CommitCount is a variable that holds the number of commits.
var GitCommitCount = "0"

// ShortCommitHash is a variable that holds the short hexadecimal hash of the last commit.
var GitShortCommitHash = "dev"

// ****************************************************************************
// GetBuildInfo() returns the current build info.
// ****************************************************************************
func GetBuildInfo() string {
	return fmt.Sprintf("%s.%s-%s", MajorVersion, GitCommitCount, GitShortCommitHash)
}

// ****************************************************************************
// IsNewerVersionAvailable() checks if a new version is available online.
// ****************************************************************************
func isNewerVersionAvailable() (bool, error) {
	remoteHash, err := fetchRemoteShortCommitHash(GitURL)
	if err != nil {
		return false, err
	}

	return GitShortCommitHash != remoteHash, nil
}

// ****************************************************************************
// fetchRemoteShortCommitHash() fetches the short commit hash from a remote repository.
// ****************************************************************************
func fetchRemoteShortCommitHash(repoURL string) (string, error) {
	repoPath := strings.TrimPrefix(repoURL, "github.com/")
	repoPath = strings.ReplaceAll(repoPath, "/", "/blob/master/")

	url := fmt.Sprintf("https://raw.githubusercontent.com/%s", repoPath)
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(body), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "commit") {
			hash := strings.Fields(strings.TrimPrefix(line, "commit "))[0]
			return hash[:7], nil // Get the first 7 characters of the hash
		}
	}

	return "", fmt.Errorf("unable to find commit hash in remote repository")
}

// ****************************************************************************
// _main() is the main function for testing purposes.
// ****************************************************************************
func _main() {
	info := GetBuildInfo()
	fmt.Println("Version:", info)

	newerVersionAvailable, err := isNewerVersionAvailable()
	if err != nil {
		fmt.Println("Error checking for newer version:", err)
		return
	}
	if newerVersionAvailable {
		fmt.Println("A new version is available online.")
	} else {
		fmt.Println("No new version is available.")
	}
}

// ****************************************************************************
// build.sh is a shell script to build the application with version information.
// ****************************************************************************
/*
#!/bin/bash

# Ensure we are in the correct directory
cd "$(dirname "$0")"

# Get the number of commits
commit_count=$(git rev-list --count HEAD)

# Get the short commit hash
short_commit_hash=$(git rev-parse --short HEAD)

# Build the application with version information
go build -ldflags="-X version.GitCommitCount=$commit_count -X version.GitShortCommitHash=$short_commit_hash" .
*/
