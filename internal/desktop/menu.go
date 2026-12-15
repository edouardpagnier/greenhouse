package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// appMenu is the menu bar shown while the main window is open. It replaces
// the Wails default, which can reload the page or leave it for a website.
func (s *Shell) appMenu() *application.Menu {
	menu := application.NewMenu()

	app := menu.AddSubmenu("Greenhouse")
	app.AddRole(application.About)
	app.Add("Check for Updates…").OnClick(func(*application.Context) { s.CheckForUpdates() })
	app.AddSeparator()
	app.Add("Settings…").SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) { s.OpenSettings() })
	app.AddSeparator()
	app.AddRole(application.Hide)
	app.AddRole(application.HideOthers)
	app.AddRole(application.UnHide)
	app.AddSeparator()
	app.AddRole(application.Quit)

	file := menu.AddSubmenu("File")
	file.Add("Ask the Gardener…").SetAccelerator("CmdOrCtrl+n").OnClick(func(*application.Context) { s.gardener.show(false) })
	file.Add("Search…").SetAccelerator("CmdOrCtrl+f").OnClick(func(*application.Context) { s.OpenSearch() })
	file.AddSeparator()
	file.AddRole(application.CloseWindow)

	menu.AddRole(application.EditMenu) // copy and paste need it
	menu.AddSubmenu("View").AddRole(application.ToggleFullscreen)
	menu.AddRole(application.WindowMenu)
	return menu
}
