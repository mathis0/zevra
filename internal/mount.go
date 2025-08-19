package internal

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Mount represents an SSHFS mount configuration
type Mount struct {
	Name       string
	Host       string
	User       string
	RemotePath string
	LocalPath  string
	Port       int
	Active     bool
}

// String returns a string representation of the mount
func (m *Mount) String() string {
	status := "inactive"
	if m.Active {
		status = "active"
	}
	return fmt.Sprintf("%s (%s@%s:%s -> %s) [%s]", 
		m.Name, m.User, m.Host, m.RemotePath, m.LocalPath, status)
}

// MountManager handles SSHFS mount operations
type MountManager struct {
	mounts []Mount
}

// NewMountManager creates a new mount manager
func NewMountManager() *MountManager {
	return &MountManager{
		mounts: make([]Mount, 0),
	}
}

// NewMountManagerWithConfig creates a new mount manager and loads from config
func NewMountManagerWithConfig() (*MountManager, error) {
	mm := &MountManager{
		mounts: make([]Mount, 0),
	}
	
	if err := mm.LoadFromConfig(); err != nil {
		return mm, err // Return manager even if config load fails
	}
	
	return mm, nil
}

// AddMount adds a new mount configuration
func (mm *MountManager) AddMount(mount Mount) {
	mm.mounts = append(mm.mounts, mount)
}

// SaveToConfig saves all mounts to the configuration file
func (mm *MountManager) SaveToConfig() error {
	config := &Config{
		Mounts: mm.mounts,
	}
	return SaveConfig(config)
}

// LoadFromConfig loads mounts from the configuration file
func (mm *MountManager) LoadFromConfig() error {
	config, err := LoadConfig()
	if err != nil {
		return err
	}
	
	mm.mounts = config.Mounts
	// Reset active status (mounts don't persist across restarts)
	for i := range mm.mounts {
		mm.mounts[i].Active = false
	}
	
	return nil
}

// expandPath expands tilde (~) and environment variables in paths
func expandPath(path string) string {
	if strings.HasPrefix(path, "~/") {
		homeDir, err := os.UserHomeDir()
		if err == nil {
			path = filepath.Join(homeDir, path[2:])
		}
	} else if path == "~" {
		homeDir, err := os.UserHomeDir()
		if err == nil {
			path = homeDir
		}
	}
	return filepath.Clean(path)
}

// GetMounts returns all configured mounts
func (mm *MountManager) GetMounts() []Mount {
	return mm.mounts
}

// Mount executes the sshfs command to mount a remote directory
func (mm *MountManager) Mount(name string) error {
	for i, mount := range mm.mounts {
		if mount.Name == name && !mount.Active {
			// Expand tilde in local path
			expandedLocalPath := expandPath(mount.LocalPath)
			
			// Ensure local directory exists
			if err := os.MkdirAll(expandedLocalPath, 0755); err != nil {
				return fmt.Errorf("failed to create local directory: %w", err)
			}

			// Build sshfs command - remove -f flag to run in background
			cmd := exec.Command("sshfs",
				fmt.Sprintf("%s@%s:%s", mount.User, mount.Host, mount.RemotePath),
				expandedLocalPath,
				"-p", fmt.Sprintf("%d", mount.Port),
				"-o", "reconnect,ServerAliveInterval=15,ServerAliveCountMax=3")

			// Capture both stdout and stderr
			output, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("failed to mount %s: %s (output: %s)", name, err.Error(), string(output))
			}

			mm.mounts[i].Active = true
			return nil
		}
	}
	return fmt.Errorf("mount %s not found or already active", name)
}

// Unmount executes the fusermount command to unmount a directory
func (mm *MountManager) Unmount(name string) error {
	for i, mount := range mm.mounts {
		if mount.Name == name && mount.Active {
			// Expand tilde in local path
			expandedLocalPath := expandPath(mount.LocalPath)
			cmd := exec.Command("fusermount", "-u", expandedLocalPath)
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("failed to unmount %s: %w", name, err)
			}

			mm.mounts[i].Active = false
			return nil
		}
	}
	return fmt.Errorf("mount %s not found or not active", name)
}

// RemoveMount removes a mount configuration
func (mm *MountManager) RemoveMount(name string) error {
	for i, mount := range mm.mounts {
		if mount.Name == name {
			// Unmount if active
			if mount.Active {
				if err := mm.Unmount(name); err != nil {
					return err
				}
			}
			// Remove from slice
			mm.mounts = append(mm.mounts[:i], mm.mounts[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("mount %s not found", name)
}

// CheckMountStatus checks if a mount is actually active by checking if the directory is mounted
func (mm *MountManager) CheckMountStatus(name string) bool {
	for _, mount := range mm.mounts {
		if mount.Name == name {
			// Expand tilde in local path
			expandedLocalPath := expandPath(mount.LocalPath)
			cmd := exec.Command("mountpoint", "-q", expandedLocalPath)
			return cmd.Run() == nil
		}
	}
	return false
}

// RefreshMountStatus refreshes the active status of all mounts
func (mm *MountManager) RefreshMountStatus() {
	for i := range mm.mounts {
		mm.mounts[i].Active = mm.CheckMountStatus(mm.mounts[i].Name)
	}
}

// GetMountByIndex returns a mount by its index in the slice
func (mm *MountManager) GetMountByIndex(index int) *Mount {
	if index >= 0 && index < len(mm.mounts) {
		return &mm.mounts[index]
	}
	return nil
}