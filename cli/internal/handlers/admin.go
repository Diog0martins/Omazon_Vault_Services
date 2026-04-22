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
	"os"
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
		fmt.Printf("Success:")
	} else {
		fmt.Printf(" ERROR (%d): %s\n", resp.StatusCode, string(body))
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
