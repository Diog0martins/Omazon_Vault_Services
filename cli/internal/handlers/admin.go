package handlers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"omazon-vault-services/cli/internal/auth"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

type AdminFileView struct {
	ID        string    `json:"id"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

type UserMetadataResponse struct {
	ID             string          `json:"id"`
	Email          string          `json:"email"`
	CreatedAt      time.Time       `json:"created_at"`
	FileCount      int             `json:"file_count"`
	TotalSizeBytes int64           `json:"total_size_bytes"`
	Files          []AdminFileView `json:"files"`
}

type UserListItem struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type SetupAdminRequest struct {
	Email          string `json:"email"`
	BootstrapToken string `json:"bootstrap_token"`
}

func RunSetupAdmin() {

	fmt.Println("Admin Configuration")

	var token, email string
	fmt.Print("Bootstrap Token: ")
	fmt.Scanln(&token)

	fmt.Print("Admin email: ")
	fmt.Scanln(&email)

	reqData := SetupAdminRequest{
		Email:          email,
		BootstrapToken: token,
	}

	sendToAPI(reqData)
}

func sendToAPI(data SetupAdminRequest) {
	jsonData, _ := json.Marshal(data)

	resp, err := http.Post("http://localhost:8080/api/setup/admin", "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatal("Connection Error:", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusCreated {
		fmt.Printf("Success")
		updateLocalToAdmin()
	} else {
		fmt.Printf(" ERROR (%d): %s\n", resp.StatusCode, string(body))
	}
}

func updateLocalToAdmin() {
	filePath := filepath.Join("credentials", "session.json")

	data, err := os.ReadFile(filePath)
	if err != nil {
		return
	}

	var creds auth.Credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		fmt.Println(" Error updating local session file.")
		return
	}

	creds.Role = "admin"

	updatedData, _ := json.MarshalIndent(creds, "", "  ")
	err = os.WriteFile(filePath, updatedData, 0600)

	if err == nil {
		fmt.Println(" [+] Local session updated to Admin. Please press Enter to refresh the menu.")
	}
}

func RunInspectUser(targetEmail string) {
	fmt.Printf("\n Account Inspection \n")
	fmt.Printf("Alvo: %s\n", targetEmail)

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Justification: ")
	reason, _ := reader.ReadString('\n')
	reason = strings.TrimSpace(reason)

	if reason == "" {
		fmt.Println("Error: Reason is mandatory to administration actions.")
		return
	}

	apiURL := fmt.Sprintf("http://localhost:8080/api/admin/users/%s?reason=%s",
		targetEmail,
		url.QueryEscape(reason),
	)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		log.Fatalf("Erro ao criar pedido: %v", err)
	}

	sessionFile, err := os.ReadFile("credentials/session.json")
	if err != nil {
		fmt.Println("Error: Session not found")
		return
	}

	var sessionData struct {
		Token string `json:"token"`
	}
	json.Unmarshal(sessionFile, &sessionData)

	req.Header.Set("Authorization", "Bearer "+sessionData.Token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Connection Error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Server Error (%d): %s\n", resp.StatusCode, string(body))
		return
	}

	var user UserMetadataResponse
	if err := json.NewDecoder(resp.Body).Decode(&user); err != nil {
		log.Fatalf("Error reading data: %v", err)
	}

	fmt.Printf("\n=== Perfil  %s ===\n", user.Email)
	fmt.Printf("ID: %s\n", user.ID)
	fmt.Printf("Joined at: %s\n", user.CreatedAt.Format("2006-01-02"))
	fmt.Printf("Total files: %d\n", user.FileCount)
	fmt.Printf("Storage Used: %s\n", formatBytes(user.TotalSizeBytes))

	fmt.Printf("\n=== Vault ===\n")
	if len(user.Files) == 0 {
		fmt.Println("The vault is empty.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "File ID\tUpload Date\tFile Size")
	fmt.Fprintln(w, "----------------\t--------------\t----------------")

	for _, f := range user.Files {

		date := f.CreatedAt.Format("2006-01-02 15:04")
		sizeStr := formatBytes(f.Size)
		fmt.Fprintf(w, "%s\t%s\t%s\n", f.ID, date, sizeStr)
	}
	w.Flush()
	fmt.Println()
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func RunListUsers() {
	fmt.Printf("\n=== Users===\n")

	apiURL := "http://localhost:8080/api/admin/users"

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		log.Fatalf("Erro ao criar pedido: %v", err)
	}

	sessionFile, err := os.ReadFile("credentials/session.json")
	if err != nil {
		fmt.Println("Error: Session not found.")
		return
	}

	var sessionData struct {
		Token string `json:"token"`
	}
	json.Unmarshal(sessionFile, &sessionData)

	req.Header.Set("Authorization", "Bearer "+sessionData.Token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Connection Error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Server Error (%d): %s\n", resp.StatusCode, string(body))
		return
	}

	var users []UserListItem
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		log.Fatalf("Error reading data: %v", err)
	}

	if len(users) == 0 {
		fmt.Println("No users at the system.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "User ID\tEmail\tRole\tJoined Date")
	fmt.Fprintln(w, "------------------------------------\t--------------------\t--------\t--------------")

	for _, u := range users {
		dateStr := u.CreatedAt.Format("2006-01-02")
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", u.ID, u.Email, strings.ToUpper(u.Role), dateStr)
	}
	w.Flush()
	fmt.Println()
}

func RunAdminDeleteFile(targetEmail string, fileID string) {
	fmt.Printf("\n Eliminação Forçada de Ficheiro \n")
	fmt.Printf("Alvo: %s\n", targetEmail)
	fmt.Printf("Ficheiro ID: %s\n", fileID)

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Justification: ")
	reason, _ := reader.ReadString('\n')
	reason = strings.TrimSpace(reason)

	if reason == "" {
		fmt.Println("Erro: Justificação é obrigatória.")
		return
	}

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: You need to login first.")
		return
	}

	url := fmt.Sprintf("http://localhost:8080/api/admin/users/%s/files/%s?reason=%s",
		targetEmail, fileID, url.QueryEscape(reason))

	req, _ := http.NewRequest("DELETE", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println(" Error contacting the server.")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		fmt.Println(" File successfully deleted from Omazon Vault!")
	} else {
		fmt.Printf(" Failed to delete. The file might not exist or you lack permission (Status Code: %d)\n", resp.StatusCode)
	}
}

func RunAdminDeleteUser(targetEmail string) {
	fmt.Printf("\n ELIMINAÇÃO TOTAL DE UTILIZADOR \n")
	fmt.Printf("Alvo: %s\n", targetEmail)
	fmt.Printf("Aviso: Isto vai apagar o perfil e TODOS os ficheiros deste utilizador no MinIO e PostgreSQL.\n")

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("\nJustification: ")
	reason, _ := reader.ReadString('\n')
	reason = strings.TrimSpace(reason)

	if reason == "" {
		fmt.Println("Erro: Justificação é obrigatória.")
		return
	}

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: You need to login first.")
		return
	}

	apiURL := fmt.Sprintf("http://localhost:8080/api/admin/users/%s?reason=%s",
		targetEmail, url.QueryEscape(reason))

	req, _ := http.NewRequest("DELETE", apiURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Erro de ligação: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		fmt.Println(" Success: User and Files deleted")
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Server Error (%d): %s\n", resp.StatusCode, string(body))
	}
}

func PromoteUserUI() {

	fmt.Println("\n--- Promote/Demote User ---")

	var targetEmail, newRole string
	fmt.Print("Enter user email: ")
	fmt.Scanln(&targetEmail)
	targetEmail = strings.TrimSpace(targetEmail)

	fmt.Print("Enter new role (admin/user): ")
	fmt.Scanln(&newRole)
	newRole = strings.ToLower(strings.TrimSpace(newRole))

	if targetEmail == "" || (newRole != "admin" && newRole != "user") {
		fmt.Println(" [!] Invalid input. Email required and role must be 'admin' or 'user'.")
		return
	}

	token := auth.GetSessionToken()
	if token == "" {
		fmt.Println(" Error: No active session found. Please login.")
		return
	}

	payload := map[string]string{
		"email": targetEmail,
		"role":  newRole,
	}
	jsonData, _ := json.Marshal(payload)

	req, err := http.NewRequest("POST", "http://localhost:8080/api/admin/update-role", bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Println(" [!] Error creating request:", err)
		return
	}

	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println(" Connection Error: Server is unreachable.")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		fmt.Printf("\n SUCCESS: %s updated to %s.\n", targetEmail, newRole)
	} else {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("\n FAILED (%d): %s\n", resp.StatusCode, string(body))
	}
}
