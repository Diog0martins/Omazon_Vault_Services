package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
)

type file_data struct {
	Chunck_metadata []byte `json:"chunck_metadata"`
	Nonce           []byte `json:"nonce"`
	Chunck_data     []byte `json:"chunck_data"`
}

// Upload Request fields
type uploadFileRequest struct {
	//File_owner    string `json:"file_owner"`
	File_metadata []byte    `json:"file_metadata"`
	File_key      []byte    `json:"file_key"`
	Nonce         []byte    `json:"nonce"`
	File_data     file_data `json:"file_data"`
}

type uploadFileResponse struct {
	File_id string `json:"file_id"`
}

func main() {

	urlAPI := "http://localhost:8080/"

	// --- UPLOAD

	fileBytes, err := os.ReadFile("README.md")
	if err != nil {
		log.Fatal("Erro ao ler ficheiro:", err)
	}

	// Simulação de metadados encriptados
	dummyMeta := []byte("metadados_encriptados_aqui")
	dummyNonce := []byte("nonce_aleatorio")
	dummyKey := []byte("chave_encriptada")

	// 2. Construir o objeto aninhado
	fileDataObj := file_data{
		Chunck_metadata: dummyMeta,
		Nonce:           dummyNonce,
		Chunck_data:     fileBytes, // O ficheiro (que será convertido para Base64 no JSON)
	}

	reqBody := uploadFileRequest{
		File_metadata: dummyMeta,
		File_key:      dummyKey,
		Nonce:         dummyNonce,
		File_data:     fileDataObj,
	}

	// 3. Converter a estrutura para JSON
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		log.Fatal("Erro ao criar JSON:", err)
	}

	// 4. Enviar o pedido
	req, err := http.NewRequest("POST", urlAPI+"api/files", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("Erro ao contactar a API: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("Status: %d\nResposta: %s\n", resp.StatusCode, string(body))

	// --- DOWNLOAD

	type response struct {
		Status  string `json:"status"`
		File_id string `json:"file_id"`
	}

	var respons response

	if err := json.Unmarshal(body, &respons); err != nil {
		fmt.Println("Error reading JSON:", err)
	}

	file_id := respons.File_id

	req, err = http.NewRequest("GET", urlAPI+"api/files/"+file_id, nil)
	if err != nil {
		log.Fatal(err)
	}

	resp, err = client.Do(req)
	if err != nil {
		log.Fatalf("Erro ao contactar a API: %v", err)
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(resp.Body)
	if resp.StatusCode == 200 {
		fmt.Println(" SUCESSO! Acesso concedido à API!")
		fmt.Println("Resposta da API:", string(body))
	} else {
		fmt.Printf(" ACESSO NEGADO (Código %d): %s\n", resp.StatusCode, string(body))
	}

	// --- LIST

	req, err = http.NewRequest("GET", urlAPI+"api/files", nil)
	if err != nil {
		log.Fatal(err)
	}

	resp, err = client.Do(req)
	if err != nil {
		log.Fatalf("Erro ao contactar a API: %v", err)
	}
	defer resp.Body.Close()

	body, _ = io.ReadAll(resp.Body)
	if resp.StatusCode == 200 {
		fmt.Println(" SUCESSO! Acesso concedido à API!")
		fmt.Println("Resposta da API:", string(body))
	} else {
		fmt.Printf(" ACESSO NEGADO (Código %d): %s\n", resp.StatusCode, string(body))
	}

	// --- DELETE

	/* 	req, err := http.NewRequest("POST", urlAPI+"api/files", nil)
	   	if err != nil {
	   		log.Fatal(err)
	   	}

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
	   	} */

}
