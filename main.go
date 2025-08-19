package main

import (
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"zevra/internal"
)

// parseSshfsCommandString parses a full SSHFS command string like "sshfs user@host:remote local"
func parseSshfsCommandString(cmdStr string) (user, host, remotePath, localPath string, port int, err error) {
	// Split the command string into parts
	parts := strings.Fields(strings.TrimSpace(cmdStr))

	// Skip "sshfs" if present at the beginning
	startIdx := 0
	if len(parts) > 0 && parts[0] == "sshfs" {
		startIdx = 1
	}

	// Need at least remote and local parts
	if len(parts) < startIdx+2 {
		err = fmt.Errorf("insufficient arguments: expected 'sshfs user@host:remote local' or 'user@host:remote local'")
		return
	}

	remote := parts[startIdx]
	localPath = parts[startIdx+1]
	port = 22 // default port

	// Parse user@host:remote_path format
	re := regexp.MustCompile(`^([^@]+)@([^:]+):(.*)$`)
	matches := re.FindStringSubmatch(remote)

	if len(matches) < 4 {
		err = fmt.Errorf("invalid remote format: expected user@host:path, got %s", remote)
		return
	}

	user = matches[1]
	host = matches[2]
	remotePath = matches[3]

	if remotePath == "" {
		remotePath = "/"
	}

	return
}

func main() {
	app := tview.NewApplication()
	mountManager, err := internal.NewMountManagerWithConfig()
	if err != nil {
		log.Printf("Warning: Failed to load config: %v", err)
	}

	// Create main layout with background
	flex := tview.NewFlex().SetDirection(tview.FlexRow)
	flex.SetBackgroundColor(tcell.ColorBlack)

	// Header with improved styling
	header := tview.NewTextView().
		SetText("🌐 SSHFS Mount Manager").
		SetTextAlign(tview.AlignCenter).
		SetTextColor(tcell.ColorLightCyan).
		SetBackgroundColor(tcell.ColorDarkBlue)
	header.SetBorder(true).
		SetBorderColor(tcell.ColorLightBlue).
		SetTitle(" 🔗 ZEVRA ").
		SetTitleColor(tcell.ColorYellow).
		SetTitleAlign(tview.AlignCenter)

	// Mount table with enhanced styling
	mountTable := tview.NewTable().
		SetBorders(true).
		SetSelectable(true, false).
		SetFixed(1, 0). // Fix header row, allow dynamic column sizing
		SetSeparator(tview.Borders.Vertical).
		SetSelectedStyle(tcell.StyleDefault.Background(tcell.ColorDarkCyan).Foreground(tcell.ColorWhite))
	mountTable.SetBorder(true).
		SetBorderColor(tcell.ColorGreen).
		SetTitle(" 📂 Mount Configurations ").
		SetTitleColor(tcell.ColorLightGreen).
		SetTitleAlign(tview.AlignCenter)

	// Function to refresh mount table
	refreshMountList := func() {
		mountTable.Clear()
		mounts := mountManager.GetMounts()

		// Set headers with improved styling
		mountTable.SetCell(0, 0, tview.NewTableCell("📡 Status").
			SetTextColor(tcell.ColorYellow).
			SetBackgroundColor(tcell.ColorDarkGray).
			SetAlign(tview.AlignCenter).
			SetSelectable(false).
			SetExpansion(0))
		mountTable.SetCell(0, 1, tview.NewTableCell("🔧 Mount Configuration").
			SetTextColor(tcell.ColorYellow).
			SetBackgroundColor(tcell.ColorDarkGray).
			SetAlign(tview.AlignLeft).
			SetSelectable(false).
			SetExpansion(1))

		if len(mounts) == 0 {
			mountTable.SetCell(1, 0, tview.NewTableCell("💤").SetAlign(tview.AlignCenter).SetExpansion(0))
			mountTable.SetCell(1, 1, tview.NewTableCell("📭 No mounts configured - Press 'a' to add or 'c' to add from command").
				SetTextColor(tcell.ColorGray).
				SetAlign(tview.AlignCenter).
				SetExpansion(1))
		} else {
			mountManager.RefreshMountStatus()
			for i, mount := range mounts {
				status := "🔴 Inactive"
				statusColor := tcell.ColorRed
				if mount.Active {
					status = "🟢 Active"
					statusColor = tcell.ColorGreen
				}

				// Status column with color coding
				mountTable.SetCell(i+1, 0, tview.NewTableCell(status).
					SetTextColor(statusColor).
					SetAlign(tview.AlignCenter).
					SetExpansion(0))

				// Mount info column with better formatting
				mountInfo := fmt.Sprintf("📁 %s\n🌐 %s@%s:%s\n📂 %s",
					mount.Name, mount.User, mount.Host, mount.RemotePath, mount.LocalPath)
				mountTable.SetCell(i+1, 1, tview.NewTableCell(mountInfo).
					SetTextColor(tcell.ColorLightBlue).
					SetAlign(tview.AlignLeft).
					SetExpansion(1))
			}
		}

		// Set selection to first data row (skip header)
		if len(mounts) > 0 {
			mountTable.Select(1, 0)
		}
	}

	// Initialize mount list
	refreshMountList()

	// Status bar with improved design
	statusBar := tview.NewTextView()
	statusBar.SetDynamicColors(true)
	statusBar.SetText("⌨️  [yellow]q[white]:quit  [green]a[white]:add  [blue]c[white]:command  [orange]e[white]:edit  [lime]m[white]:mount  [red]u[white]:unmount  [darkred]d[white]:delete  [purple]r[white]:refresh").
		SetTextAlign(tview.AlignCenter).
		SetTextColor(tcell.ColorWhite).
		SetBackgroundColor(tcell.ColorDarkSlateGray)
	statusBar.SetBorder(true).
		SetBorderColor(tcell.ColorPurple).
		SetTitle(" ⚡ Quick Actions ").
		SetTitleColor(tcell.ColorFuchsia).
		SetTitleAlign(tview.AlignCenter)

	// Layout
	flex.AddItem(header, 3, 0, false).
		AddItem(mountTable, 0, 1, true).
		AddItem(statusBar, 3, 0, false)

	// Key bindings
	// Edit mount dialog
	showEditMountDialog := func(mountIndex int) {
		mounts := mountManager.GetMounts()
		if mountIndex < 0 || mountIndex >= len(mounts) {
			return
		}

		existingMount := mounts[mountIndex]

		form := tview.NewForm()
		form.SetBorder(true).
			SetBorderColor(tcell.ColorOrange).
			SetTitle(" ✏️  Edit Mount Configuration ").
			SetTitleColor(tcell.ColorOrange).
			SetTitleAlign(tview.AlignCenter).
			SetBackgroundColor(tcell.ColorDarkSlateBlue)

		var name, host, user, remotePath, localPath, port string
		name = existingMount.Name
		host = existingMount.Host
		user = existingMount.User
		remotePath = existingMount.RemotePath
		localPath = existingMount.LocalPath
		port = fmt.Sprintf("%d", existingMount.Port)

		// Set input capture for the form to handle Escape key
		form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
			if event.Key() == tcell.KeyEscape {
				app.SetRoot(flex, true)
				return nil
			}
			return event
		})

		form.AddInputField("📝 Name:", name, 20, nil, func(text string) {
			name = text
		}).
			AddInputField("🌐 Host/IP:", host, 30, nil, func(text string) {
				host = text
			}).
			AddInputField("👤 Username:", user, 20, nil, func(text string) {
				user = text
			}).
			AddInputField("📂 Remote Path:", remotePath, 40, nil, func(text string) {
				remotePath = text
			}).
			AddInputField("💾 Local Path:", localPath, 40, nil, func(text string) {
				localPath = text
			}).
			AddInputField("🔌 Port:", port, 10, func(textToCheck string, lastChar rune) bool {
				_, err := strconv.Atoi(textToCheck)
				return err == nil
			}, func(text string) {
				port = text
			}).
			AddButton("Save", func() {
				if name == "" || host == "" || user == "" || localPath == "" {
					statusBar.SetText("Error: All fields except remote path are required")
					return
				}

				portNum := 22
				if port != "" {
					if p, err := strconv.Atoi(port); err == nil {
						portNum = p
					}
				}

				if remotePath == "" {
					remotePath = "/"
				}

				// If mount is currently active, unmount it first
				if existingMount.Active {
					if err := mountManager.Unmount(existingMount.Name); err != nil {
						statusBar.SetText(fmt.Sprintf("Failed to unmount before edit: %v", err))
						app.SetRoot(flex, true)
						return
					}
				}

				// Remove old mount
				if err := mountManager.RemoveMount(existingMount.Name); err != nil {
					statusBar.SetText(fmt.Sprintf("Failed to remove old mount: %v", err))
					app.SetRoot(flex, true)
					return
				}

				// Add updated mount
				mount := internal.Mount{
					Name:       name,
					Host:       host,
					User:       user,
					RemotePath: remotePath,
					LocalPath:  localPath,
					Port:       portNum,
					Active:     false,
				}

				mountManager.AddMount(mount)
				if err := mountManager.SaveToConfig(); err != nil {
					statusBar.SetText(fmt.Sprintf("Mount updated but save failed: %v", err))
				} else {
					statusBar.SetText("Mount updated and saved successfully")
				}
				refreshMountList()
				app.SetRoot(flex, true)
			}).
			AddButton("Cancel", func() {
				app.SetRoot(flex, true)
			})

		app.SetRoot(form, true)
	}

	// Add mount dialog
	showAddMountDialog := func() {
		form := tview.NewForm()
		form.SetBorder(true).
			SetBorderColor(tcell.ColorGreen).
			SetTitle(" ➕ Add New Mount Configuration ").
			SetTitleColor(tcell.ColorGreen).
			SetTitleAlign(tview.AlignCenter).
			SetBackgroundColor(tcell.ColorDarkSlateBlue)

		var name, host, user, remotePath, localPath, port string

		// Set input capture for the form to handle Escape key
		form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
			if event.Key() == tcell.KeyEscape {
				app.SetRoot(flex, true)
				return nil
			}
			return event
		})

		form.AddInputField("📝 Name:", "", 20, nil, func(text string) {
			name = text
		}).
			AddInputField("🌐 Host/IP:", "", 30, nil, func(text string) {
				host = text
			}).
			AddInputField("👤 Username:", "", 20, nil, func(text string) {
				user = text
			}).
			AddInputField("📂 Remote Path:", "/", 40, nil, func(text string) {
				remotePath = text
			}).
			AddInputField("💾 Local Path:", "", 40, nil, func(text string) {
				localPath = text
			}).
			AddInputField("🔌 Port:", "22", 10, func(textToCheck string, lastChar rune) bool {
				_, err := strconv.Atoi(textToCheck)
				return err == nil
			}, func(text string) {
				port = text
			}).
			AddButton("Add", func() {
				if name == "" || host == "" || user == "" || localPath == "" {
					statusBar.SetText("Error: All fields except remote path are required")
					return
				}

				portNum := 22
				if port != "" {
					if p, err := strconv.Atoi(port); err == nil {
						portNum = p
					}
				}

				if remotePath == "" {
					remotePath = "/"
				}

				mount := internal.Mount{
					Name:       name,
					Host:       host,
					User:       user,
					RemotePath: remotePath,
					LocalPath:  localPath,
					Port:       portNum,
					Active:     false,
				}

				mountManager.AddMount(mount)
				if err := mountManager.SaveToConfig(); err != nil {
					statusBar.SetText(fmt.Sprintf("Mount added but save failed: %v", err))
				} else {
					statusBar.SetText("Mount added and saved successfully")
				}
				refreshMountList()
				app.SetRoot(flex, true)
			}).
			AddButton("Cancel", func() {
				app.SetRoot(flex, true)
			})

		app.SetRoot(form, true)
	}

	// Add mount from SSHFS command dialog
	showAddFromCommandDialog := func() {
		form := tview.NewForm()
		form.SetBorder(true).
			SetBorderColor(tcell.ColorLightCyan).
			SetTitle(" 💻 Add Mount from SSHFS Command ").
			SetTitleColor(tcell.ColorLightCyan).
			SetTitleAlign(tview.AlignCenter).
			SetBackgroundColor(tcell.ColorDarkSlateBlue)

		var commandStr, nameStr string

		// Set input capture for the form to handle Escape key
		form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
			if event.Key() == tcell.KeyEscape {
				app.SetRoot(flex, true)
				return nil
			}
			return event
		})

		form.AddInputField("💻 SSHFS Command:", "sshfs user@host:/remote/path /local/path", 60, nil, func(text string) {
			commandStr = text
		}).
			AddInputField("📝 Mount Name (optional):", "", 20, nil, func(text string) {
				nameStr = text
			}).
			AddButton("Parse & Add", func() {
				if commandStr == "" {
					statusBar.SetText("Error: SSHFS command is required")
					return
				}

				user, host, remotePath, localPath, port, err := parseSshfsCommandString(commandStr)
				if err != nil {
					statusBar.SetText(fmt.Sprintf("Error parsing command: %v", err))
					return
				}

				// Generate name if not provided
				name := nameStr
				if name == "" {
					name = fmt.Sprintf("%s-%s", host, strings.ReplaceAll(remotePath, "/", "-"))
					if name == host+"-" {
						name = host + "-root"
					}
				}

				mount := internal.Mount{
					Name:       name,
					Host:       host,
					User:       user,
					RemotePath: remotePath,
					LocalPath:  localPath,
					Port:       port,
					Active:     false,
				}

				mountManager.AddMount(mount)
				if err := mountManager.SaveToConfig(); err != nil {
					statusBar.SetText(fmt.Sprintf("Mount added but save failed: %v", err))
				} else {
					statusBar.SetText("Mount added and saved successfully")
				}
				refreshMountList()
				app.SetRoot(flex, true)
			}).
			AddButton("Cancel", func() {
				app.SetRoot(flex, true)
			})

		app.SetRoot(form, true)
	}

	// Delete confirmation dialog
	showDeleteConfirmDialog := func(mountName string) {
		modal := tview.NewModal().
			SetText(fmt.Sprintf("🗑️  Are you sure you want to delete mount '%s'?\n\nThis action cannot be undone.", mountName)).
			AddButtons([]string{"🗑️ Delete", "❌ Cancel"}).
			SetBackgroundColor(tcell.ColorDarkRed).
			SetTextColor(tcell.ColorWhite).
			SetButtonBackgroundColor(tcell.ColorRed).
			SetButtonTextColor(tcell.ColorWhite).
			SetDoneFunc(func(buttonIndex int, buttonLabel string) {
				if buttonLabel == "🗑️ Delete" {
					if err := mountManager.RemoveMount(mountName); err != nil {
						statusBar.SetText(fmt.Sprintf("Error removing mount: %v", err))
					} else {
						if err := mountManager.SaveToConfig(); err != nil {
							statusBar.SetText(fmt.Sprintf("Mount removed but save failed: %v", err))
						} else {
							statusBar.SetText("Mount removed and saved successfully")
						}
						refreshMountList()
					}
				}
				app.SetRoot(flex, true)
			})

		modal.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
			if event.Key() == tcell.KeyEscape {
				app.SetRoot(flex, true)
				return nil
			}
			return event
		})

		app.SetRoot(modal, false)
	}

	// Set input capture only for the main flex layout
	flex.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Rune() {
		case 'q':
			app.Stop()
			return nil
		case 'a':
			showAddMountDialog()
			return nil
		case 'c':
			showAddFromCommandDialog()
			return nil
		case 'e':
			// Edit selected mount
			row, _ := mountTable.GetSelection()
			mounts := mountManager.GetMounts()
			// Subtract 1 for header row
			selectedIndex := row - 1
			if selectedIndex >= 0 && selectedIndex < len(mounts) {
				showEditMountDialog(selectedIndex)
			}
			return nil
		case 'd':
			// Delete selected mount with confirmation
			row, _ := mountTable.GetSelection()
			mounts := mountManager.GetMounts()
			// Subtract 1 for header row
			selectedIndex := row - 1
			if selectedIndex >= 0 && selectedIndex < len(mounts) {
				mountName := mounts[selectedIndex].Name
				showDeleteConfirmDialog(mountName)
			}
			return nil
		case 'm':
			// Mount selected item
			row, _ := mountTable.GetSelection()
			mounts := mountManager.GetMounts()
			// Subtract 1 for header row
			selectedIndex := row - 1
			if selectedIndex >= 0 && selectedIndex < len(mounts) {
				mountName := mounts[selectedIndex].Name
				if mounts[selectedIndex].Active {
					statusBar.SetText("Mount is already active")
				} else {
					statusBar.SetText(fmt.Sprintf("Mounting %s...", mountName))
					go func() {
						if err := mountManager.Mount(mountName); err != nil {
							app.QueueUpdateDraw(func() {
								statusBar.SetText(fmt.Sprintf("Mount failed: %v", err))
							})
						} else {
							app.QueueUpdateDraw(func() {
								refreshMountList()
								statusBar.SetText(fmt.Sprintf("Mount %s successful", mountName))
							})
						}
					}()
				}
			}
			return nil
		case 'u':
			// Unmount selected item
			row, _ := mountTable.GetSelection()
			mounts := mountManager.GetMounts()
			// Subtract 1 for header row
			selectedIndex := row - 1
			if selectedIndex >= 0 && selectedIndex < len(mounts) {
				mountName := mounts[selectedIndex].Name
				if !mounts[selectedIndex].Active {
					statusBar.SetText("Mount is not active")
				} else {
					statusBar.SetText(fmt.Sprintf("Unmounting %s...", mountName))
					go func() {
						if err := mountManager.Unmount(mountName); err != nil {
							app.QueueUpdateDraw(func() {
								statusBar.SetText(fmt.Sprintf("Unmount failed: %v", err))
							})
						} else {
							app.QueueUpdateDraw(func() {
								refreshMountList()
								statusBar.SetText(fmt.Sprintf("Unmount %s successful", mountName))
							})
						}
					}()
				}
			}
			return nil
		case 'r':
			refreshMountList()
			statusBar.SetText("Mount list refreshed")
			return nil
		}
		return event
	})

	if err := app.SetRoot(flex, true).Run(); err != nil {
		log.Fatalf("Error running application: %v", err)
	}
}

