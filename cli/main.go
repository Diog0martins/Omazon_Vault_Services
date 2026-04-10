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

	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "omazon://") {

		if auth.GetSessionToken() == "" {
			ui.Login()
		}
		if auth.GetSessionToken() != "" {
			handlers.DownloadFromLink(os.Args[1])
		}
		return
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
