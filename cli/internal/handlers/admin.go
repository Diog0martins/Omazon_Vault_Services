package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
)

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
