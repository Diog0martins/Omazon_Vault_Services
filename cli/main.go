package main

import (
	"fmt"
	"omazon-vault-services/cli/internal/api"
	"omazon-vault-services/cli/internal/auth"
	"omazon-vault-services/cli/internal/handlers"
	"omazon-vault-services/cli/internal/ui"
	"os"
	"strings"
)

func main() {

	if len(os.Args) > 1 {
		input := os.Args[1]

		if strings.HasPrefix(input, "omazon://public/") {
			fmt.Println("Downloading...")
			handlers.DownloadPublicLink(input)
			return
		}
	}

	if len(os.Args) < 2 {
		fmt.Println("Uso: go run cli/main.go <comando>")
		fmt.Println("Comandos disponíveis: login, ping")
		return
	}
	comando := os.Args[1]

	switch comando {
	case "login":
		ui.Login()
		ui.ShowInteractiveMenu()

	case "setup-admin":
		handlers.RunSetupAdmin()

	case "admin":
		if len(os.Args) < 3 {
			fmt.Println("Uss: ./cli admin [list | inspect <email>]")
			return
		}

		switch os.Args[2] {
		case "inspect":
			if len(os.Args) < 4 {
				fmt.Println("Error: Need a email ")
				return
			}
			email := os.Args[3]
			handlers.RunInspectUser(email)
		case "list":
			handlers.RunListUsers()
		default:
			fmt.Println("Command not found. Use 'list' or 'inspect'.")
		}

	case "ping":
		api.PingAPI()

	case "status":
		auth.Status()

	case "logout":
		auth.Logout()

	default:
		fmt.Printf(" Comando desconhecido: '%s'\n", comando)
		fmt.Println(" Comandos disponíveis: login, logout, status, ping")
	}
}
