package file

type file_data struct {
	Chunck_metadata []byte `json:"chunck_metadata"`
	Nonce           []byte `json:"nonce"`
	Chunck_data     []byte `json:"chunck_data"`
}
