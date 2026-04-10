package file

type file_data struct {
	Chunk_metadata       []byte `json:"chunk_metadata"`
	Nonce                []byte `json:"nonce"`
	Encrypted_chunk_data []byte `json:"encrypted_chunk_data"`
}
