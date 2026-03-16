package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	fmt.Println(" A iniciar o processo de login no Omazon Vault...")

	tokenChan := make(chan string)

	srv := &http.Server{Addr: ":9999"}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("token")
		if token != "" {
			fmt.Fprintf(w, "Login efetuado com sucesso! Pode fechar este separador e voltar ao terminal.")
			tokenChan <- token
		} else {
			fmt.Fprintf(w, "Erro: Token não recebido.")
			tokenChan <- ""
		}
	})

	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Erro no servidor CLI: %v", err)
		}
	}()

	urlAPI := "http://localhost:8080/auth/login"
	fmt.Println("A abrir o browser em:", urlAPI)
	openBrowser(urlAPI)

	token := <-tokenChan

	if token != "" {
		fmt.Println("\n Login concluído com sucesso!")

		err := saveTokenLocally(token)
		if err != nil {
			fmt.Printf(" AVISO: O login funcionou, mas não foi possível guardar o token: %v\n", err)
		} else {
			fmt.Println(" Sessão guardada localmente em: credentials/session.json")
		}

	} else {
		fmt.Println("\n Falha no login. Nenhum token recebido.")
	}

	srv.Shutdown(context.Background())
}

func openBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	case "linux":
		err = exec.Command("xdg-open", url).Start()
	default:
		err = fmt.Errorf("sistema operativo não suportado")
	}

	if err != nil {
		log.Printf("Não foi possível abrir o browser automaticamente. Aceda manualmente em: %s\n", url)
	}
}

type Credentials struct {
	Token string `json:"token"`
}

func saveTokenLocally(token string) error {
	credDir := "credentials"

	if err := os.MkdirAll(credDir, 0700); err != nil {
		return fmt.Errorf("falha ao criar a pasta de credenciais: %w", err)
	}

	creds := Credentials{Token: token}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return fmt.Errorf("falha ao formatar as credenciais: %w", err)
	}

	filePath := filepath.Join(credDir, "session.json")
	return os.WriteFile(filePath, data, 0600)
}
