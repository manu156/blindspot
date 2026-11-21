package testdata

import (
	"errors"
	"fmt"
)

func allocateIP(networkID string) (string, error) {
	return "172.17.0.2", nil
}

func releaseIP(networkID string, ip string) error {
	return nil
}

func setupContainerCgroups(containerID string) error {
	return errors.New("cgroup v2 controller memory quota exceeded")
}

// CreateContainerEndpoint mimics the Docker Moby daemon container creation sequence
// (daemon/create.go / libnetwork).
//
// Root Cause:
// When container creation is invoked, an IP address is reserved in the network pool
// via allocateIP(). If a subsequent setup step fails (e.g. cgroup limit configuration),
// the error path returns immediately without invoking releaseIP().
// This permanently leaks the IP address in Docker's IPAM database.
func CreateContainerEndpoint(networkID string, containerID string) (string, error) {
	if networkID == "" {
		return "", errors.New("networkID cannot be empty")
	}
	if containerID == "" {
		return "", errors.New("containerID cannot be empty")
	}

	// State mutation: allocate IP in network driver
	ip, err := allocateIP(networkID)
	if err != nil {
		return "", fmt.Errorf("ip allocation failed: %w", err)
	}

	// BLINDSPOT: Subsequent failure returns error without calling releaseIP()!
	err = setupContainerCgroups(containerID)
	if err != nil {
		return "", fmt.Errorf("cgroup initialization failed: %w", err)
	}

	return ip, nil
}
