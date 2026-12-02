package main

import (
	"fmt"

	"data-proxy/internal/app"
	"data-proxy/internal/config"
	"data-proxy/internal/services"
	"data-proxy/modules"
)

func serve(cfgPath string) error {
	return app.Run(cfgPath, modules.List(), modules.Access())
}

func printAccess(cfgPath string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	fmt.Print(services.AccessReport(cfg, modules.List(), modules.Access()))
	return nil
}

// resetAdmin sets a new admin password (and login, with -user). No restart needed.
func resetAdmin(cfgPath, user string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	user, pass, err := services.ResetAdmin(cfg.Admin.StateDir, user)
	if err != nil {
		return err
	}
	fmt.Printf("Admin login changed.\n\n")
	fmt.Printf("  User:      %s\n", user)
	fmt.Printf("  Password:  %s\n\n", pass)
	fmt.Printf("Save the password now. It is shown only once.\n")
	return nil
}
