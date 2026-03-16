package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type Credentials struct {
	Token string `json:"token"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: go run cli/main.go <comando>")
		fmt.Println("Comandos disponíveis: login, ping")
		return
	}

	comando := os.Args[1]

	switch comando {
	case "login":
		login()
	case "ping":
		pingAPI()
	case "status":
		status()
	case "logout":
		logout()
	default:
		fmt.Printf(" Comando desconhecido: '%s'\n", comando)
		fmt.Println(" Comandos disponíveis: login, logout, status, ping")
	}
}

func pingAPI() {
	filePath := filepath.Join("credentials", "session.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println("ERRO: Não tem sessão iniciada.")
		return
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println("ERRO: Erro ao ler as credenciais.")
		return
	}

	req, err := http.NewRequest("GET", "http://localhost:8080/api/ping", nil)
	if err != nil {
		log.Fatal(err)
	}

	req.Header.Add("Authorization", "Bearer "+creds.Token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Erro ao contactar a API: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == 200 {
		fmt.Println(" SUCESSO! Acesso concedido à API!")
		fmt.Println("Resposta da API:", string(body))
	} else {
		fmt.Printf(" ACESSO NEGADO (Código %d): %s\n", resp.StatusCode, string(body))
	}
}

func login() {
	fmt.Println(" A iniciar o processo de login no Omazon Vault...")

	tokenChan := make(chan string)
	srv := &http.Server{Addr: ":9999"}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("token")
		if token != "" {
			fmt.Fprintf(w, "Login efetuado com sucesso! Podes fechar este separador e voltar ao teu terminal.")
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
	openBrowser(urlAPI)

	token := <-tokenChan

	if token != "" {
		fmt.Println("\n Login concluído com sucesso!")
		if err := saveTokenLocally(token); err != nil {
			fmt.Printf(" AVISO: Não foi possível guardar o token: %v\n", err)
		} else {
			fmt.Println(" Sessão guardada localmente em: credentials/session.json")
		}
	} else {
		fmt.Println("\n Falha no login. Nenhum token recebido.")
	}

	srv.Shutdown(context.Background())
}

func status() {
	filePath := filepath.Join("credentials", "session.json")

	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Println(" Estado: Desligado (Offline).")
		return
	}

	var creds Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println(" O ficheiro de sessão está corrompido.")
		return
	}

	fmt.Println(" Estado: Ligado (Online).")
	fmt.Printf(" Chave de acesso detetada (Início: %s...)\n", creds.Token[:15])
}

func logout() {
	filePath := filepath.Join("credentials", "session.json")
	err := os.Remove(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println(" Nenhuma sessão ativa encontrada.")
		} else {
			fmt.Printf(" Erro ao fazer logout: %v\n", err)
		}
		return
	}

	fmt.Println(" Logout efetuado com sucesso!")
}

func saveTokenLocally(token string) error {
	credDir := "credentials"
	if err := os.MkdirAll(credDir, 0700); err != nil {
		return err
	}
	creds := Credentials{Token: token}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(credDir, "session.json"), data, 0600)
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
	}
	if err != nil {
		fmt.Printf("Abre este link no browser: %s\n", url)
	}
}
